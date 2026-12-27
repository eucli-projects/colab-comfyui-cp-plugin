package comfyuicolab

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"colab-comfyui-cp-plugin/internal/protocol"
	"colab-comfyui-cp-plugin/modules/colab"
	"colab-comfyui-cp-plugin/modules/comfyui"
)

const (
	oauthCodeExchangeTimeout    = 30 * time.Second
	accountIdentityProbeTimeout = 12 * time.Second
	allAccountsRefreshTimeout   = 25 * time.Second
	rcloneImportTimeout         = 30 * time.Second
	postImportDriveScanTimeout  = 20 * time.Second
	driveScanTimeout            = 45 * time.Second
	encryptedRescueTimeout      = 5 * time.Minute
)

// HTTPHandler exposes the unified private API under /api/plugins/<id>/* for this plugin's cockpit UI.
func (p *Plugin) HTTPHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/guide", p.handleGuideIndex)
	mux.HandleFunc("/guide/", p.handleGuideArticle)
	mux.HandleFunc("/overview", p.handleOverview)
	p.registerAccountRoutes(mux)
	p.registerDriveRoutes(mux)
	p.registerCatalogRoutes(mux)
	p.registerInstanceRoutes(mux)
	return mux
}

func (p *Plugin) handleOverview(w http.ResponseWriter, _ *http.Request) {
	profs := make([]string, 0, len(p.opts.Profiles))
	for k := range p.opts.Profiles {
		profs = append(profs, k)
	}
	sort.Strings(profs)
	recs, sum := p.ledger.List()
	defAccID := ""
	if def, ok := p.accounts.Default(); ok {
		defAccID = def.ID
	}
	outputs := comfyui.ListRecentOutputs(p.host.OutputDir, 0)
	writeJSON(w, http.StatusOK, map[string]any{
		"plugin_id":          p.id,
		"default_hardware":   p.opts.DefaultHardware,
		"default_profile":    p.opts.DefaultProfile,
		"profiles":           profs,
		"hardware_catalog":   colab.HardwareCatalog(),
		"drive_root":         p.effectiveDriveRoot(),
		"drive_config":       p.driveConfigStatus(),
		"accounts":           p.accountViews(),
		"default_account_id": defAccID,
		"usage":              p.overviewUsage(),
		"instances":          p.richInstances(),
		"records":            recs,
		"ledger_summary":     sum,
		"models":             p.models.List(),
		"model_bundles":      p.models.ListBundles(),
		"credentials":        p.creds.Status(),
		"prefs":              p.prefs.Get(),
		"drive_cache":        p.driveCache.Load(),
		"outputs":            outputs,
		"outputs_total":      len(outputs),
	})
}

func (p *Plugin) registerAccountRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/accounts", p.handleAccounts)
	mux.HandleFunc("/accounts/oauth/start", p.handleAccountOAuthStart)
	mux.HandleFunc("/accounts/oauth/complete", p.handleAccountOAuthComplete)
	mux.HandleFunc("/accounts/import-system", p.handleAccountImportSystem)
	mux.HandleFunc("/accounts/update", p.handleAccountUpdate)
	mux.HandleFunc("/accounts/refresh", p.handleAccountRefresh)
}

func (p *Plugin) handleAccounts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"accounts":           p.accountViews(),
			"default_account_id": p.defaultAccountID(),
			"usage":              p.overviewUsage(),
		})
	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "缺少账号 id 参数"})
			return
		}
		if active := p.activeInstancesForAccount(id); active > 0 {
			writeJSON(w, http.StatusConflict, map[string]string{"message": fmt.Sprintf("该账号当前仍有 %d 个运行中的 Colab 实例，请先退卡停机后再移除", active)})
			return
		}
		if err := p.accounts.Delete(id); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"deleted":            id,
			"accounts":           p.accountViews(),
			"default_account_id": p.defaultAccountID(),
			"usage":              p.overviewUsage(),
		})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use GET or DELETE"})
	}
}

func (p *Plugin) defaultAccountID() string {
	if def, ok := p.accounts.Default(); ok {
		return def.ID
	}
	return ""
}

func (p *Plugin) handleAccountOAuthStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use POST"})
		return
	}
	oCtx, oCancel := p.detachedContext(protocol.ShortControlTimeout)
	defer oCancel()
	res, err := p.oauth.StartFlow(oCtx, p.opts.ColabBin)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (p *Plugin) handleAccountOAuthComplete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use POST"})
		return
	}
	var body struct {
		FlowID string `json:"flow_id"`
		Code   string `json:"code"`
		Label  string `json:"label"`
		Tier   string `json:"tier"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}
	exCtx, exCancel := p.detachedContext(oauthCodeExchangeTimeout)
	creds, email, err := p.oauth.ExchangeCode(exCtx, body.FlowID, body.Code)
	exCancel()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}
	p.upsertAndRespondAccount(w, creds, colab.AccountMeta{
		Label:  body.Label,
		Email:  email,
		Tier:   body.Tier,
		Source: "oauth_web",
	})
}

func (p *Plugin) handleAccountImportSystem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use POST"})
		return
	}
	var body struct {
		Label string `json:"label"`
		Tier  string `json:"tier"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	impCtx, impCancel := p.detachedContext(protocol.ShortControlTimeout)
	creds, err := colab.ReadSystemKeyringCredentials(impCtx, p.opts.ColabBin)
	impCancel()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}
	email := p.probeImportedAccountEmail(creds)
	p.upsertAndRespondAccount(w, creds, colab.AccountMeta{
		Label:  body.Label,
		Email:  email,
		Tier:   body.Tier,
		Source: "system_import",
	})
}

func (p *Plugin) probeImportedAccountEmail(creds colab.AuthorizedUserCredentials) string {
	tmpDir, err := os.MkdirTemp("", "cp-import-probe-*")
	if err != nil {
		return ""
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	tmpCred := filepath.Join(tmpDir, "credentials.json")
	tmpSess := filepath.Join(tmpDir, "sessions.json")
	raw, err := json.Marshal(creds)
	if err != nil || os.WriteFile(tmpCred, raw, 0o600) != nil {
		return ""
	}
	wCtx, wCancel := p.detachedContext(accountIdentityProbeTimeout)
	defer wCancel()
	if who, wErr := p.colabCli.WithIsolatedADC(tmpCred, tmpSess).WhoAmI(wCtx); wErr == nil && who.Email != "" {
		return who.Email
	}
	return ""
}

func (p *Plugin) upsertAndRespondAccount(w http.ResponseWriter, creds colab.AuthorizedUserCredentials, meta colab.AccountMeta) {
	saved, updated, err := p.accounts.UpsertAuthorizedUser(creds, meta)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"message": err.Error()})
		return
	}
	uCtx, uCancel := p.detachedContext(accountIdentityProbeTimeout)
	_, _ = p.refreshAccountUsage(uCtx, saved.ID)
	uCancel()
	if latest, ok := p.accounts.Get(saved.ID); ok {
		saved = latest
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account":  saved,
		"updated":  updated,
		"accounts": p.accountViews(),
		"usage":    p.overviewUsage(),
	})
}

func (p *Plugin) handleAccountUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use POST"})
		return
	}
	var body struct {
		ID         string `json:"id"`
		Label      string `json:"label"`
		Tier       string `json:"tier"`
		SetDefault bool   `json:"set_default"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}
	meta, err := p.accounts.UpdateMeta(body.ID, body.Label, body.Tier, body.SetDefault)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"account":            meta,
		"accounts":           p.accountViews(),
		"default_account_id": p.defaultAccountID(),
	})
}

func (p *Plugin) handleAccountRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use POST"})
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if id := strings.TrimSpace(body.ID); id != "" {
		uCtx, cancel := p.detachedContext(protocol.ShortControlTimeout)
		defer cancel()
		info, err := p.refreshAccountUsage(uCtx, id)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"message": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"usage":    info,
			"accounts": p.accountViews(),
			"summary":  p.overviewUsage(),
		})
		return
	}
	uCtx, cancel := p.detachedContext(allAccountsRefreshTimeout)
	defer cancel()
	agg, errs, err := p.refreshAllUsage(uCtx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"usage":    agg,
		"accounts": p.accountViews(),
		"errors":   errs,
	})
}

func (p *Plugin) registerDriveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/credentials", p.handleCredentials)
	mux.HandleFunc("/usage/refresh", p.handleUsageRefresh)
	mux.HandleFunc("/drive/config", p.handleDriveConfig)
	mux.HandleFunc("/drive/import-rclone", p.handleDriveImportRclone)
	mux.HandleFunc("/drive/ssh/ensure", p.handleDriveSSHEnsure)
	mux.HandleFunc("/drive/scan", p.handleDriveScan)
	mux.HandleFunc("/rescue", p.handleRescue)
}

func (p *Plugin) handleCredentials(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, p.creds.Status())
	case http.MethodPost:
		var body struct {
			HFToken string `json:"hf_token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
			return
		}
		st, err := p.creds.SetHFToken(body.HFToken)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, st)
	case http.MethodDelete:
		st, err := p.creds.ClearHFToken()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"message": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, st)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use GET/POST/DELETE"})
	}
}

func (p *Plugin) handleUsageRefresh(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AccountID string `json:"account_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if id := strings.TrimSpace(body.AccountID); id != "" {
		uCtx, cancel := p.detachedContext(protocol.ShortControlTimeout)
		defer cancel()
		info, err := p.refreshAccountUsage(uCtx, id)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"message": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, info)
		return
	}
	uCtx, cancel := p.detachedContext(allAccountsRefreshTimeout)
	defer cancel()
	info, _, err := p.refreshAllUsage(uCtx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (p *Plugin) handleDriveConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, p.driveConfigStatus())
	case http.MethodPost:
		var body colab.DriveConfigManualUpdate
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
			return
		}
		if err := p.driveCfg.UpdateManual(body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, p.driveConfigStatus())
	case http.MethodDelete:
		if err := p.driveCfg.Clear(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"message": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, p.driveConfigStatus())
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use GET/POST/DELETE"})
	}
}

func (p *Plugin) handleDriveImportRclone(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use POST"})
		return
	}
	var body struct {
		RcloneConfig string `json:"rclone_config,omitempty"`
		DriveRemote  string `json:"drive_remote,omitempty"`
		RescueRemote string `json:"rescue_remote,omitempty"`
		DriveRoot    string `json:"drive_root,omitempty"`
		SkipScan     bool   `json:"skip_scan,omitempty"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	impCtx, impCancel := p.detachedContext(rcloneImportTimeout)
	impRes, err := p.driveCfg.ImportFromRcloneConfig(
		impCtx,
		p.opts.RcloneBin,
		body.RcloneConfig,
		body.DriveRemote,
		body.RescueRemote,
		body.DriveRoot,
	)
	impCancel()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
		return
	}
	var snap *colab.DriveScanSnapshot
	scanErrStr := ""
	if !body.SkipScan {
		scanCtx, cancel := p.detachedContext(postImportDriveScanTimeout)
		s, sErr := p.runDriveScan(scanCtx)
		cancel()
		if sErr != nil {
			scanErrStr = sErr.Error()
		} else {
			snap = &s
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"drive_config": p.driveConfigStatus(),
		"import":       impRes,
		"snapshot":     snap,
		"scan_error":   scanErrStr,
	})
}

func (p *Plugin) handleDriveSSHEnsure(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use POST"})
		return
	}
	_, _, created, err := p.driveCfg.EnsurePortableSSHKey()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"created":      created,
		"drive_config": p.driveConfigStatus(),
	})
}

func (p *Plugin) handleDriveScan(w http.ResponseWriter, _ *http.Request) {
	scanCtx, cancel := p.detachedContext(driveScanTimeout)
	defer cancel()
	snap, err := p.runDriveScan(scanCtx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (p *Plugin) handleRescue(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use POST"})
		return
	}
	resCtx, cancel := p.detachedContext(encryptedRescueTimeout)
	defer cancel()
	res, err := p.runEncryptedRescue(resCtx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (p *Plugin) registerCatalogRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/prefs", p.handlePrefs)
	mux.HandleFunc("/model-bundles", p.handleModelBundles)
	mux.HandleFunc("/models", p.handleModels)
	mux.HandleFunc("/ledger", p.handleLedger)
}

func (p *Plugin) effectiveLocalIdleSeconds() int {
	if p.prefs != nil {
		if m := p.prefs.IdleTimeoutMinutes(); m > 0 {
			return m * 60
		}
	}
	return p.opts.LocalIdleSeconds
}

func (p *Plugin) effectiveRemoteIdleSeconds() int {
	localSec := p.effectiveLocalIdleSeconds()
	if p.prefs != nil && p.prefs.IdleTimeoutMinutes() > 0 {
		return localSec + 240
	}
	if p.opts.RemoteIdleSeconds > localSec {
		return p.opts.RemoteIdleSeconds
	}
	return localSec + 240
}

func (p *Plugin) handlePrefs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, p.prefs.Get())
	case http.MethodPost:
		var body struct {
			AutoSyncOutputs    *bool `json:"auto_sync_outputs"`
			IdleTimeoutMinutes *int  `json:"idle_timeout_minutes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
			return
		}
		if body.AutoSyncOutputs == nil && body.IdleTimeoutMinutes == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "at least one preference field is required"})
			return
		}
		updated, err := p.prefs.Update(body.AutoSyncOutputs, body.IdleTimeoutMinutes)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
			return
		}
		p.notifyChanged()
		writeJSON(w, http.StatusOK, updated)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use GET or POST"})
	}
}

func (p *Plugin) handleModelBundles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"bundles": p.models.ListBundles()})
	case http.MethodPost:
		var b comfyui.ModelBundle
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
			return
		}
		list, err := p.models.UpsertBundle(b)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"bundles": list})
	case http.MethodDelete:
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "missing bundle id"})
			return
		}
		list := p.models.RemoveBundle(id)
		writeJSON(w, http.StatusOK, map[string]any{"bundles": list})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use GET/POST/DELETE"})
	}
}

func (p *Plugin) handleModels(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"models": p.models.List()})
	case http.MethodPost:
		var m comfyui.CatalogModel
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
			return
		}
		list, err := p.models.Add(m)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"models": list})
	case http.MethodDelete:
		list := p.models.Remove(r.URL.Query().Get("filename"))
		writeJSON(w, http.StatusOK, map[string]any{"models": list})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use GET/POST/DELETE"})
	}
}

func (p *Plugin) handleLedger(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		recs, sum := p.ledger.List()
		writeJSON(w, http.StatusOK, map[string]any{"records": recs, "summary": sum})
	case http.MethodDelete:
		p.ledger.Clear()
		writeJSON(w, http.StatusOK, map[string]any{"cleared": true})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use GET or DELETE"})
	}
}

func (p *Plugin) registerInstanceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/instances/start", p.handleInstancesStart)
	mux.HandleFunc("/instances/stop", p.handleInstancesStop)
	mux.HandleFunc("/instances/models/pull", p.handleInstancesPullModels)
}

func (p *Plugin) handleInstancesStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use POST"})
		return
	}
	var body struct {
		InstanceID      string   `json:"instance_id,omitempty"`
		AccountID       string   `json:"account_id,omitempty"`
		Profile         string   `json:"profile,omitempty"`
		Version         string   `json:"version,omitempty"`
		Hardware        string   `json:"hardware,omitempty"`
		HighMem         bool     `json:"high_mem,omitempty"`
		LocalPort       int      `json:"local_port,omitempty"`
		SelectedBundles []string `json:"selected_bundles,omitempty"`
		SelectedModels  []string `json:"selected_models,omitempty"`
		SkipAssets      bool     `json:"skip_assets,omitempty"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	rawParams, _ := json.Marshal(StartParams{
		AccountID:       body.AccountID,
		Profile:         body.Profile,
		Version:         body.Version,
		Hardware:        body.Hardware,
		HighMem:         body.HighMem,
		LocalPort:       body.LocalPort,
		SelectedBundles: body.SelectedBundles,
		SelectedModels:  body.SelectedModels,
		SkipAssets:      body.SkipAssets,
	})
	sum, err := p.StartAsync(protocol.StartRequest{
		PluginID:   p.id,
		InstanceID: body.InstanceID,
		Params:     rawParams,
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"message": err.Error()})
		return
	}
	status := http.StatusAccepted
	if sum.State == protocol.StateReady {
		status = http.StatusOK
	}
	writeJSON(w, status, sum)
}

func (p *Plugin) handleInstancesStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"message": "use POST"})
		return
	}
	var body struct {
		InstanceID string `json:"instance_id,omitempty"`
		Reason     string `json:"reason,omitempty"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if err := p.Stop(context.Background(), body.InstanceID, body.Reason); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"instances": p.richInstances()})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
