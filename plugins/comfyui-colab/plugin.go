package comfyuicolab

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"colab-comfyui-cp-plugin/internal/plugin"
	"colab-comfyui-cp-plugin/internal/protocol"
	"colab-comfyui-cp-plugin/internal/rescue"
	"colab-comfyui-cp-plugin/modules/colab"
	"colab-comfyui-cp-plugin/modules/comfyui"
	"colab-comfyui-cp-plugin/plugins/comfyui-colab/assets"
)

type runningInstance struct {
	mu                sync.Mutex
	id                string
	sessionName       string
	accountID         string
	accountLabel      string
	accountEmail      string
	state             string
	profile           string
	version           string
	hardware          string
	highMem           bool
	region            string
	regionLabel       string
	selectedModels    []string
	localURL          string
	localPort         int
	agentPort         int
	agentURL          string
	agentToken        string
	startedAt         time.Time
	lastActivityAt    time.Time
	activeJobs        int
	lastError         string
	startBalance      *float64
	hourlyRate        float64
	tunnelCancel      context.CancelFunc
	tunnelAlive       bool
	bootCancel        context.CancelFunc
	runtimeCtx        context.Context
	runtimeCancel     context.CancelFunc
	stopRequested     bool
	startWaitCh       chan struct{}
	startErr          error
	downloads         map[string]*ModelDownloadProgress
	dlQueue           [][]comfyui.ModelSource
	dlWorkerRunning   bool
	dlPollRunning     bool
	lastComfyPromptID string
	syncMu            sync.Mutex
	syncedKeys        map[string]struct{}
}

// Plugin is the thin vertical scenario assembly composing modules/colab + modules/comfyui.
type Plugin struct {
	id         string
	opts       Options
	host       plugin.HostContext
	colabCli   *colab.Client
	accounts   *colab.AccountStore
	oauth      *colab.OAuthFlowManager
	ledger     *colab.LedgerStore
	driveCfg   *colab.DriveConfigStore
	driveCache *colab.DriveCacheStore
	models     *comfyui.ModelCatalogStore
	creds      *comfyui.CredentialsStore
	prefs      *PrefsStore

	mu                sync.Mutex
	instances         map[string]*runningInstance
	nextSeq           int
	lifecycleCtx      context.Context
	lifecycleCancel   context.CancelFunc
	bootOverride      func(ctx context.Context, inst *runningInstance, profName string, profCfg comfyui.ProfileOptions, params StartParams) (string, *float64, float64, error)
	modelPullOverride func(ctx context.Context, inst *runningInstance, batch []comfyui.ModelSource, emit func(ModelDownloadProgress)) error
}

func Factory(id string, raw map[string]any) (plugin.ScenarioPlugin, error) {
	opts, err := ParseOptions(raw)
	if err != nil {
		return nil, err
	}
	return &Plugin{
		id:   id,
		opts: opts,
		colabCli: colab.NewClient(colab.ClientConfig{
			ColabBin:        opts.ColabBin,
			ColabConfigPath: opts.ColabConfigPath,
			SSHBin:          opts.SSHBin,
			SSHHost:         opts.SSHHost,
			SSHIdentityPub:  opts.SSHIdentityPub,
			SSHIdentityKey:  opts.SSHIdentityKey,
			SessionName:     opts.SessionName,
		}),
		accounts:   colab.NewAccountStore(),
		oauth:      colab.NewOAuthFlowManager(),
		ledger:     colab.NewLedgerStore(),
		driveCfg:   colab.NewDriveConfigStore(),
		driveCache: colab.NewDriveCacheStore(),
		models:     comfyui.NewModelCatalogStore(),
		creds:      comfyui.NewCredentialsStore(),
		prefs:      NewPrefsStore(),
		instances:  make(map[string]*runningInstance),
	}, nil
}

func (p *Plugin) Manifest() plugin.PluginManifest {
	return plugin.PluginManifest{
		Name:        "ComfyUI × Colab",
		Type:        PluginType,
		Version:     protocol.ServerVersion,
		Description: "一站式 Google Colab 算力部署 ComfyUI 场景插件（多账号并发隔离账号池、全档位 GPU/TPU/CPU 参数可选、余额账本、Drive 整合包、多模型勾选、多实例并发与断网加密抢救）",
		Tags:        []string{"Colab 多账号", "Colab GPU/TPU", "ComfyUI", "Drive 整合包", "加密抢救", "多实例"},
		Actions:     []string{"generate", "run-workflow", "usage", "rescue", "drive-scan", "build-assets", "pull-models"},
	}
}

func (p *Plugin) Init(_ context.Context, host plugin.HostContext) error {
	p.host = host
	if err := p.accounts.SetDir(host.DataDir); err != nil {
		return err
	}
	if err := p.ledger.SetDir(host.DataDir); err != nil {
		return err
	}
	if err := p.driveCfg.SetDir(host.DataDir); err != nil {
		return err
	}
	if err := p.driveCache.SetDir(host.DataDir); err != nil {
		return err
	}
	if err := p.models.Init(host.DataDir, p.opts.Profiles); err != nil {
		return err
	}
	if err := p.creds.SetDir(host.DataDir); err != nil {
		return err
	}
	if err := p.prefs.SetDir(host.DataDir); err != nil {
		return err
	}
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	p.lifecycleCtx = lifeCtx
	p.lifecycleCancel = lifeCancel
	go p.runSupervision(lifeCtx)
	return nil
}

func (p *Plugin) baseLifecycleContext() context.Context {
	if p.lifecycleCtx != nil {
		return p.lifecycleCtx
	}
	return context.Background()
}

func (p *Plugin) detachedContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(p.baseLifecycleContext(), timeout)
}

func (p *Plugin) Shutdown(ctx context.Context) error {
	err := p.Stop(ctx, "all", "server_shutdown")
	if p.lifecycleCancel != nil {
		p.lifecycleCancel()
	}
	return err
}

func (p *Plugin) UIAssets() (fs.FS, string) {
	return assets.UIFS(), "index.html"
}

func (p *Plugin) emitLog(instID, prefix, line string) {
	msg := line
	if instID != "" {
		msg = fmt.Sprintf("[%s] %s %s", instID, prefix, line)
	} else if prefix != "" {
		msg = fmt.Sprintf("%s %s", prefix, line)
	}
	log.Printf("[comfyui-colab] %s", msg)
	if p.host.Events != nil {
		p.host.Events.EmitLog(p.id, msg)
	}
}

func (p *Plugin) notifyChanged() {
	if p.host.Events != nil {
		p.host.Events.NotifyInstancesChanged()
	}
}

func (p *Plugin) sortedInstancesLocked() []*runningInstance {
	list := make([]*runningInstance, 0, len(p.instances))
	for _, inst := range p.instances {
		list = append(list, inst)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].id < list[j].id })
	return list
}

func (p *Plugin) toInstanceSummary(inst *runningInstance) protocol.InstanceSummary {
	inst.mu.Lock()
	id := inst.id
	accLabel := inst.accountLabel
	st := inst.state
	prof := inst.profile
	ver := inst.version
	hw := inst.hardware
	highMem := inst.highMem
	regionLabel := inst.regionLabel
	if regionLabel == "" {
		regionLabel = inst.region
	}
	localURL := inst.localURL
	startedAt := inst.startedAt
	lastAct := inst.lastActivityAt
	activeJobs := inst.activeJobs
	hourlyRate := inst.hourlyRate
	lastErr := inst.lastError
	inst.mu.Unlock()

	var uptimeSec, idleSec int64
	var estCost float64
	if !startedAt.IsZero() && (st == protocol.StateReady || st == protocol.StateStopping) {
		uptimeSec = int64(time.Since(startedAt).Seconds())
		if hourlyRate > 0 {
			estCost = math.Round((hourlyRate*(float64(uptimeSec)/3600.0))*1000) / 1000
		}
	}
	if !lastAct.IsZero() && st == protocol.StateReady {
		idleSec = int64(time.Since(lastAct).Seconds())
	}
	idleRem := int64(p.effectiveLocalIdleSeconds()) - idleSec
	if idleRem < 0 {
		idleRem = 0
	}

	tags := []string{}
	if accLabel != "" {
		tags = append(tags, accLabel)
	}
	if hw != "" {
		tags = append(tags, hw)
	}
	if highMem {
		tags = append(tags, "高内存")
	}
	if regionLabel != "" {
		tags = append(tags, regionLabel)
	}
	if prof != "" {
		tags = append(tags, prof)
	}
	if ver != "" {
		tags = append(tags, ver)
	}

	costVal := "计费中"
	if estCost > 0 {
		costVal = fmt.Sprintf("%.2f CU", estCost)
	} else if strings.EqualFold(hw, "CPU") {
		costVal = "0.00 CU"
	}

	return protocol.InstanceSummary{
		ID:        id,
		PluginID:  p.id,
		Title:     fmt.Sprintf("ComfyUI (%s · %s)", hw, prof),
		State:     st,
		AccessURL: localURL,
		StartedAt: startedAt,
		Tags:      tags,
		Metrics: []protocol.MetricItem{
			{Label: "已运行", Value: formatDurationShort(uptimeSec)},
			{Label: "空闲倒计时", Value: formatDurationShort(idleRem)},
			{Label: "预计消耗", Value: costVal},
			{Label: "当前任务", Value: fmt.Sprintf("%d 个", activeJobs)},
		},
		LastError: lastErr,
	}
}

type richInstanceView struct {
	ID                 string                  `json:"id"`
	SessionName        string                  `json:"session_name"`
	AccountID          string                  `json:"account_id,omitempty"`
	AccountLabel       string                  `json:"account_label,omitempty"`
	AccountEmail       string                  `json:"account_email,omitempty"`
	State              string                  `json:"state"`
	Profile            string                  `json:"profile"`
	Version            string                  `json:"version,omitempty"`
	Hardware           string                  `json:"hardware"`
	HighMem            bool                    `json:"high_mem,omitempty"`
	Region             string                  `json:"region,omitempty"`
	RegionLabel        string                  `json:"region_label,omitempty"`
	SelectedModels     []string                `json:"selected_models,omitempty"`
	ModelDownloads     []ModelDownloadProgress `json:"model_downloads,omitempty"`
	LocalURL           string                  `json:"local_url"`
	LocalPort          int                     `json:"local_port"`
	TunnelAlive        bool                    `json:"tunnel_alive"`
	StartedAt          string                  `json:"started_at,omitempty"`
	UptimeSeconds      int64                   `json:"uptime_seconds"`
	IdleSeconds        int64                   `json:"idle_seconds"`
	LocalIdleLimitSec  int                     `json:"local_idle_limit_seconds"`
	RemoteIdleLimitSec int                     `json:"remote_idle_limit_seconds"`
	ActiveJobs         int                     `json:"active_jobs"`
	HourlyRate         float64                 `json:"hourly_rate"`
	EstimatedCost      float64                 `json:"estimated_cost"`
	LastError          string                  `json:"last_error,omitempty"`
}

func (p *Plugin) richInstances() []richInstanceView {
	p.mu.Lock()
	list := p.sortedInstancesLocked()
	p.mu.Unlock()

	out := make([]richInstanceView, 0, len(list))
	for _, inst := range list {
		inst.mu.Lock()
		var uptimeSec, idleSec int64
		var estCost float64
		if !inst.startedAt.IsZero() && (inst.state == protocol.StateReady || inst.state == protocol.StateStopping) {
			uptimeSec = int64(time.Since(inst.startedAt).Seconds())
			if inst.hourlyRate > 0 {
				estCost = math.Round((inst.hourlyRate*(float64(uptimeSec)/3600.0))*1000) / 1000
			}
		}
		if !inst.lastActivityAt.IsZero() && inst.state == protocol.StateReady {
			idleSec = int64(time.Since(inst.lastActivityAt).Seconds())
		}
		startedStr := ""
		if !inst.startedAt.IsZero() {
			startedStr = inst.startedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, richInstanceView{
			ID:                 inst.id,
			SessionName:        inst.sessionName,
			AccountID:          inst.accountID,
			AccountLabel:       inst.accountLabel,
			AccountEmail:       inst.accountEmail,
			State:              inst.state,
			Profile:            inst.profile,
			Version:            inst.version,
			Hardware:           inst.hardware,
			HighMem:            inst.highMem,
			Region:             inst.region,
			RegionLabel:        inst.regionLabel,
			SelectedModels:     append([]string(nil), inst.selectedModels...),
			ModelDownloads:     snapshotDownloadsLocked(inst),
			LocalURL:           inst.localURL,
			LocalPort:          inst.localPort,
			TunnelAlive:        inst.tunnelAlive,
			StartedAt:          startedStr,
			UptimeSeconds:      uptimeSec,
			IdleSeconds:        idleSec,
			LocalIdleLimitSec:  p.effectiveLocalIdleSeconds(),
			RemoteIdleLimitSec: p.effectiveRemoteIdleSeconds(),
			ActiveJobs:         inst.activeJobs,
			HourlyRate:         inst.hourlyRate,
			EstimatedCost:      estCost,
			LastError:          inst.lastError,
		})
		inst.mu.Unlock()
	}
	return out
}

func (p *Plugin) Instances() []protocol.InstanceSummary {
	p.mu.Lock()
	list := p.sortedInstancesLocked()
	p.mu.Unlock()
	out := make([]protocol.InstanceSummary, 0, len(list))
	for _, inst := range list {
		out = append(out, p.toInstanceSummary(inst))
	}
	return out
}

func (p *Plugin) resolveProfile(name string) (string, comfyui.ProfileOptions, error) {
	target := strings.TrimSpace(name)
	if target == "" {
		target = p.opts.DefaultProfile
	}
	prof, ok := p.opts.Profiles[target]
	if !ok {
		return "", comfyui.ProfileOptions{}, fmt.Errorf("unknown profile %q", target)
	}
	return target, prof, nil
}

type accountView struct {
	colab.AccountMeta
	ActiveInstances int `json:"active_instances"`
}

func (p *Plugin) accountViews() []accountView {
	metas := p.accounts.List()
	counts := map[string]int{}
	p.mu.Lock()
	for _, inst := range p.instances {
		inst.mu.Lock()
		if inst.state != protocol.StateStopped && inst.accountID != "" {
			counts[inst.accountID]++
		}
		inst.mu.Unlock()
	}
	p.mu.Unlock()

	views := make([]accountView, 0, len(metas))
	for _, m := range metas {
		views = append(views, accountView{
			AccountMeta:     m,
			ActiveInstances: counts[m.ID],
		})
	}
	return views
}

func (p *Plugin) activeInstancesForAccount(accountID string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, inst := range p.instances {
		inst.mu.Lock()
		if inst.state != protocol.StateStopped && inst.accountID == accountID {
			n++
		}
		inst.mu.Unlock()
	}
	return n
}

func (p *Plugin) overviewUsage() *colab.UsageInfo {
	if p.accounts.Count() == 0 {
		return p.ledger.LastUsage()
	}
	totBal, hasBal, totRate, hasRate := p.accounts.AggregateUsage()
	if !hasBal && !hasRate {
		return p.ledger.LastUsage()
	}
	activeTotal := 0
	latestChecked := ""
	for _, a := range p.accounts.List() {
		if a.LastUsage != nil {
			activeTotal += a.LastUsage.ActiveCount
			if a.LastUsage.CheckedAt > latestChecked {
				latestChecked = a.LastUsage.CheckedAt
			}
		}
	}
	return &colab.UsageInfo{
		Balance:     totBal,
		HasBalance:  hasBal,
		HourlyRate:  totRate,
		HasRate:     hasRate,
		ActiveCount: activeTotal,
		CheckedAt:   latestChecked,
	}
}

func (p *Plugin) effectiveDriveRoot() string {
	return p.driveCfg.EffectiveDriveRoot(p.opts.DriveRoot)
}

func (p *Plugin) resolveDriveOAuth() (*rescue.DriveOAuth, error) {
	if o := p.driveCfg.DriveOAuth(); o != nil {
		return o, nil
	}
	if strings.TrimSpace(p.opts.RcloneConfig) != "" && strings.TrimSpace(p.opts.DriveRemote) != "" {
		return rescue.ExtractDriveOAuth(p.opts.RcloneConfig, p.opts.DriveRemote)
	}
	return nil, nil
}

func (p *Plugin) resolveRescueCrypt() (*rescue.CryptInfo, error) {
	if c := p.driveCfg.RescueCrypt(); c != nil {
		return c, nil
	}
	if strings.TrimSpace(p.opts.RcloneConfig) != "" && strings.TrimSpace(p.opts.RescueRemote) != "" {
		return rescue.ExtractRescueCrypt(p.opts.RcloneConfig, p.opts.RescueRemote)
	}
	return nil, nil
}

func (p *Plugin) applyPortableSSH(cli *colab.Client) *colab.Client {
	if cli == nil {
		return nil
	}
	if strings.TrimSpace(p.opts.SSHIdentityKey) != "" || strings.TrimSpace(p.opts.SSHIdentityPub) != "" {
		return cli
	}
	if keyPath, pubPath, _, err := p.driveCfg.EnsurePortableSSHKey(); err == nil {
		return cli.WithSSHIdentity(keyPath, pubPath)
	}
	return cli
}

func (p *Plugin) driveConfigStatus() colab.DriveConfigStatus {
	hostHasDrive := strings.TrimSpace(p.opts.RcloneConfig) != "" && strings.TrimSpace(p.opts.DriveRemote) != ""
	hostHasRescue := strings.TrimSpace(p.opts.RcloneConfig) != "" && strings.TrimSpace(p.opts.RescueRemote) != ""
	hostHasSSH := strings.TrimSpace(p.opts.SSHIdentityKey) != "" && strings.TrimSpace(p.opts.SSHIdentityPub) != ""
	return p.driveCfg.Status(p.opts.DriveRoot, hostHasDrive, hostHasRescue, hostHasSSH)
}

func (p *Plugin) runDriveScan(ctx context.Context) (colab.DriveScanSnapshot, error) {
	oauth, err := p.resolveDriveOAuth()
	if err != nil {
		return colab.DriveScanSnapshot{}, err
	}
	snap, err := colab.ScanGoogleDriveWithOAuth(ctx, oauth, p.effectiveDriveRoot())
	if err != nil {
		return colab.DriveScanSnapshot{}, err
	}
	p.driveCache.Save(snap)
	return snap, nil
}

func (p *Plugin) runEncryptedRescue(ctx context.Context) (map[string]any, error) {
	rescueInfo, err := p.resolveRescueCrypt()
	if err != nil {
		return nil, fmt.Errorf("read rescue crypt config: %w", err)
	}
	oauth, err := p.resolveDriveOAuth()
	if err != nil {
		return nil, fmt.Errorf("read drive oauth config: %w", err)
	}
	return colab.PullEncryptedRescueWithOAuth(ctx, oauth, rescueInfo, filepath.Join(p.host.GlobalDataDir, "rescued"))
}

func (p *Plugin) resolveColabClient(accountID string) (*colab.Client, colab.AccountMeta, bool, error) {
	reqID := strings.TrimSpace(accountID)
	if strings.EqualFold(reqID, "system") {
		return p.colabCli, colab.AccountMeta{ID: "system", Label: "系统默认 CLI"}, false, nil
	}
	if reqID == "" && p.accounts.Count() == 0 {
		return p.colabCli, colab.AccountMeta{ID: "system", Label: "系统默认 CLI"}, false, nil
	}
	meta, rt, err := p.accounts.ResolveRuntime(reqID)
	if err != nil {
		return nil, colab.AccountMeta{}, false, err
	}
	return p.colabCli.WithIsolatedADC(rt.CredentialsPath, rt.SessionsPath), meta, true, nil
}

func (p *Plugin) refreshAccountUsage(ctx context.Context, accountID string) (colab.UsageInfo, error) {
	cli, meta, isPool, err := p.resolveColabClient(accountID)
	if err != nil {
		return colab.UsageInfo{}, err
	}
	info, uErr := cli.Usage(ctx)
	if isPool {
		if uErr != nil {
			_ = p.accounts.SaveUsage(meta.ID, info, uErr.Error())
			return info, uErr
		}
		_ = p.accounts.SaveUsage(meta.ID, info, "")
		if agg := p.overviewUsage(); agg != nil {
			p.ledger.SaveUsage(*agg)
		}
		return info, nil
	}
	if uErr != nil {
		return info, uErr
	}
	p.ledger.SaveUsage(info)
	return info, nil
}

func (p *Plugin) refreshAllUsage(ctx context.Context) (colab.UsageInfo, map[string]string, error) {
	metas := p.accounts.List()
	if len(metas) == 0 {
		info, err := p.refreshAccountUsage(ctx, "system")
		return info, nil, err
	}
	var wg sync.WaitGroup
	var errMu sync.Mutex
	errs := map[string]string{}
	successes := 0
	for _, m := range metas {
		meta := m
		wg.Add(1)
		go func() {
			defer wg.Done()
			aCtx, cancel := context.WithTimeout(ctx, protocol.ShortControlTimeout)
			defer cancel()
			_, err := p.refreshAccountUsage(aCtx, meta.ID)
			errMu.Lock()
			if err != nil {
				errs[meta.ID] = err.Error()
			} else {
				successes++
			}
			errMu.Unlock()
		}()
	}
	wg.Wait()
	var agg colab.UsageInfo
	if u := p.overviewUsage(); u != nil {
		agg = *u
		p.ledger.SaveUsage(agg)
	}
	if successes == 0 && len(errs) > 0 {
		for _, msg := range errs {
			return agg, errs, fmt.Errorf("全部账号刷新失败：%s", msg)
		}
	}
	return agg, errs, nil
}

func (p *Plugin) refreshUsage(ctx context.Context) (colab.UsageInfo, error) {
	info, _, err := p.refreshAllUsage(ctx)
	return info, err
}

var (
	_ plugin.ScenarioPlugin    = (*Plugin)(nil)
	_ plugin.UIProvider        = (*Plugin)(nil)
	_ plugin.HTTPRouteProvider = (*Plugin)(nil)
)
