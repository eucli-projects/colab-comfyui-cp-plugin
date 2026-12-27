package comfyuicolab

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"colab-comfyui-cp-plugin/internal/protocol"
	"colab-comfyui-cp-plugin/modules/colab"
	"colab-comfyui-cp-plugin/modules/comfyui"
)

const (
	usageSnapshotProbeTimeout = 8 * time.Second
	hourlyRateProbeTimeout    = 6 * time.Second
	stopStartingWaitTimeout   = 5 * time.Second
	tunnelHealthPollStep      = 1 * time.Second
)

// StartAsync validates parameters, registers the instance in "starting" state,
// and launches cloud provisioning/bootstrap on the plugin's independent lifecycle context
// so frontend navigation, page reload, or HTTP disconnect NEVER aborts an in-progress boot.
func (p *Plugin) StartAsync(req protocol.StartRequest) (protocol.InstanceSummary, error) {
	sum, _, _, err := p.beginStart(req)
	return sum, err
}

func (p *Plugin) Start(ctx context.Context, req protocol.StartRequest) (protocol.InstanceSummary, error) {
	sum, inst, waitCh, err := p.beginStart(req)
	if err != nil {
		return protocol.InstanceSummary{}, err
	}
	if waitCh == nil || inst == nil {
		return sum, nil
	}
	select {
	case <-ctx.Done():
		return protocol.InstanceSummary{}, ctx.Err()
	case <-waitCh:
		inst.mu.Lock()
		sErr := inst.startErr
		inst.mu.Unlock()
		if sErr != nil {
			return protocol.InstanceSummary{}, sErr
		}
		return p.toInstanceSummary(inst), nil
	}
}

func (p *Plugin) beginStart(req protocol.StartRequest) (protocol.InstanceSummary, *runningInstance, <-chan struct{}, error) {
	var params StartParams
	if len(req.Params) > 0 {
		_ = json.Unmarshal(req.Params, &params)
	}
	profName, profCfg, err := p.resolveProfile(params.Profile)
	if err != nil {
		return protocol.InstanceSummary{}, nil, nil, err
	}
	hw := strings.TrimSpace(params.Hardware)
	if hw == "" {
		hw = p.opts.DefaultHardware
	}
	spec, ok := colab.LookupHardware(hw)
	if !ok {
		return protocol.InstanceSummary{}, nil, nil, fmt.Errorf("unsupported Colab accelerator %q", hw)
	}
	hw = spec.ID
	highMem := params.HighMem && spec.SupportsHighMem

	_, accMeta, _, err := p.resolveColabClient(params.AccountID)
	if err != nil {
		return protocol.InstanceSummary{}, nil, nil, err
	}

	p.mu.Lock()
	instID := p.resolveStartInstanceIDLocked(req.InstanceID, accMeta.ID, profName, hw, highMem)

	inst, exists := p.instances[instID]
	if exists {
		inst.mu.Lock()
		if inst.state == protocol.StateReady {
			inst.lastActivityAt = time.Now()
			localURL := inst.localURL
			inst.mu.Unlock()
			p.mu.Unlock()
			probeCtx, probeCancel := context.WithTimeout(p.baseLifecycleContext(), protocol.ProbeTimeout)
			healthy := comfyui.NewClient(localURL).Healthy(probeCtx)
			probeCancel()
			if healthy {
				return p.toInstanceSummary(inst), inst, nil, nil
			}
			_ = p.Stop(context.Background(), instID, "unhealthy_before_reuse")
			return p.beginStart(req)
		}
		if inst.state == protocol.StateStarting && inst.startWaitCh != nil {
			ch := inst.startWaitCh
			inst.mu.Unlock()
			p.mu.Unlock()
			return p.toInstanceSummary(inst), inst, ch, nil
		}
		inst.mu.Unlock()
	}

	port, agentPort, pErr := p.allocateInstancePortsLocked(params.LocalPort)
	if pErr != nil {
		p.mu.Unlock()
		return protocol.InstanceSummary{}, nil, nil, pErr
	}
	localURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	agentURL := fmt.Sprintf("http://127.0.0.1:%d", agentPort)
	agentToken := generateModelAgentToken()

	sessionName := p.opts.SessionName
	if instID != "primary" {
		sessionName = sanitizeSessionName(p.opts.SessionName + "-" + instID)
	}

	initialModels, _, resolvedNames := p.models.ResolveBundlesAndModels(profCfg, params.SelectedBundles, params.SelectedModels)

	waitCh := make(chan struct{})
	bootCtx, bootCancel := context.WithCancel(p.baseLifecycleContext())
	rtCtx, rtCancel := context.WithCancel(p.baseLifecycleContext())
	inst = &runningInstance{
		id:             instID,
		sessionName:    sessionName,
		accountID:      accMeta.ID,
		accountLabel:   accMeta.Label,
		accountEmail:   accMeta.Email,
		state:          protocol.StateStarting,
		profile:        profName,
		version:        strings.TrimSpace(params.Version),
		hardware:       hw,
		highMem:        highMem,
		selectedModels: append([]string(nil), resolvedNames...),
		localURL:       localURL,
		localPort:      port,
		agentPort:      agentPort,
		agentURL:       agentURL,
		agentToken:     agentToken,
		bootCancel:     bootCancel,
		runtimeCtx:     rtCtx,
		runtimeCancel:  rtCancel,
		startWaitCh:    waitCh,
		downloads:      make(map[string]*ModelDownloadProgress),
		syncedKeys:     make(map[string]struct{}),
	}
	p.instances[instID] = inst
	p.mu.Unlock()

	p.notifyChanged()

	go p.finishBootAsync(bootCtx, bootCancel, inst, accMeta, profName, profCfg, params, resolvedNames, initialModels)
	return p.toInstanceSummary(inst), inst, waitCh, nil
}

func (p *Plugin) resolveStartInstanceIDLocked(requestedID, accountID, profName, hw string, highMem bool) string {
	if id := strings.TrimSpace(requestedID); id != "" {
		return id
	}
	for _, existing := range p.sortedInstancesLocked() {
		existing.mu.Lock()
		same := (existing.state == protocol.StateReady || existing.state == protocol.StateStarting) &&
			existing.accountID == accountID &&
			existing.profile == profName && strings.EqualFold(existing.hardware, hw) && existing.highMem == highMem
		existing.mu.Unlock()
		if same {
			return existing.id
		}
	}
	if len(p.instances) == 0 {
		return "primary"
	}
	p.nextSeq++
	return fmt.Sprintf("inst-%d", p.nextSeq+1)
}

func (p *Plugin) allocateInstancePortsLocked(requestedLocalPort int) (int, int, error) {
	used := make(map[int]bool, len(p.instances)*2)
	for _, existing := range p.instances {
		existing.mu.Lock()
		if existing.localPort > 0 {
			used[existing.localPort] = true
		}
		if existing.agentPort > 0 {
			used[existing.agentPort] = true
		}
		existing.mu.Unlock()
	}

	pickPort := func(preferred int) (int, error) {
		for offset := 0; offset < 50; offset++ {
			cand := preferred + offset
			if used[cand] {
				continue
			}
			if p.host.AllocatePort != nil {
				allocated, err := p.host.AllocatePort(cand)
				if err == nil && allocated > 0 && !used[allocated] {
					used[allocated] = true
					return allocated, nil
				}
			} else {
				used[cand] = true
				return cand, nil
			}
		}
		ephemeral, err := allocateEphemeralLoopbackPort()
		if err != nil {
			return 0, err
		}
		used[ephemeral] = true
		return ephemeral, nil
	}

	preferred := requestedLocalPort
	if preferred <= 0 {
		preferred = p.opts.DefaultLocalPort
	}
	port, err := pickPort(preferred)
	if err != nil {
		return 0, 0, err
	}
	agentPort, err := pickPort(port + 1000)
	if err != nil {
		return 0, 0, err
	}
	return port, agentPort, nil
}

func (p *Plugin) finishBootAsync(
	bootCtx context.Context,
	bootCancel context.CancelFunc,
	inst *runningInstance,
	accMeta colab.AccountMeta,
	profName string,
	profCfg comfyui.ProfileOptions,
	params StartParams,
	resolvedNames []string,
	initialModels []comfyui.ModelSource,
) {
	defer bootCancel()

	bootFn := p.bootInstance
	if p.bootOverride != nil {
		bootFn = p.bootOverride
	}
	actualSess, startBal, rate, bootErr := bootFn(bootCtx, inst, profName, profCfg, params)

	inst.mu.Lock()
	wasStopped := inst.stopRequested
	inst.bootCancel = nil
	if wasStopped && bootErr == nil {
		bootErr = fmt.Errorf("instance stopped during startup")
	}
	inst.startErr = bootErr
	if bootErr != nil {
		inst.state = protocol.StateStopped
		inst.lastError = bootErr.Error()
	} else {
		now := time.Now()
		inst.state = protocol.StateReady
		inst.sessionName = actualSess
		inst.startedAt = now
		inst.lastActivityAt = now
		inst.startBalance = startBal
		inst.hourlyRate = rate
		inst.lastError = ""
	}
	waitCh := inst.startWaitCh
	inst.startWaitCh = nil
	localURL := inst.localURL
	instID := inst.id
	hw := inst.hardware
	highMem := inst.highMem
	region := inst.region
	regionLabel := inst.regionLabel
	startedAt := inst.startedAt
	inst.mu.Unlock()

	if waitCh != nil {
		close(waitCh)
	}

	if bootErr != nil {
		p.mu.Lock()
		if cur, ok := p.instances[instID]; ok && cur == inst {
			delete(p.instances, instID)
		}
		p.mu.Unlock()
		if !wasStopped {
			p.emitLog(instID, "[error]", fmt.Sprintf("instance startup failed: %v", bootErr))
			p.ledger.RecordFailedWithAccount(instID, actualSess, accMeta.ID, accMeta.Label, accMeta.Email, profName, hw, bootErr.Error())
			if p.host.Events != nil {
				p.host.Events.EmitEvent("instance.start_failed", map[string]any{
					"plugin_id":   p.id,
					"instance_id": instID,
					"error":       bootErr.Error(),
				})
			}
		}
		p.notifyChanged()
		return
	}

	p.ledger.RecordStarted(colab.LedgerRecord{
		InstanceID:     instID,
		SessionName:    actualSess,
		AccountID:      accMeta.ID,
		AccountLabel:   accMeta.Label,
		AccountEmail:   accMeta.Email,
		Profile:        profName,
		Hardware:       hw,
		HighMem:        highMem,
		Region:         region,
		RegionLabel:    regionLabel,
		LocalURL:       localURL,
		SelectedModels: append([]string(nil), resolvedNames...),
		StartedAt:      startedAt.UTC().Format(time.RFC3339),
		StartBalance:   startBal,
		HourlyRate:     ptrIfPos(rate),
	})
	p.notifyChanged()

	// Decoupled background model pull: launch selected model downloads AFTER ComfyUI is already ready.
	if !params.SkipAssets && len(initialModels) > 0 {
		if _, err := p.EnqueueModelDownloads(instID, initialModels); err != nil {
			p.emitLog(instID, "[models]", fmt.Sprintf("enqueue initial model downloads failed: %v", err))
		}
	}
}

func (p *Plugin) bootInstance(
	ctx context.Context,
	inst *runningInstance,
	profName string,
	profCfg comfyui.ProfileOptions,
	params StartParams,
) (string, *float64, float64, error) {
	bootCtx, cancel := context.WithTimeout(ctx, protocol.BootstrapTimeout)
	defer cancel()

	instCli, accMeta, _, err := p.resolveColabClient(inst.accountID)
	if err != nil {
		return "", nil, 0, err
	}

	var startBal *float64
	uCtx, uCancel := context.WithTimeout(bootCtx, usageSnapshotProbeTimeout)
	if info, uErr := p.refreshAccountUsage(uCtx, inst.accountID); uErr == nil && info.HasBalance {
		val := info.Balance
		startBal = &val
	}
	uCancel()

	p.emitLog(inst.id, "[colab]", fmt.Sprintf("provisioning %s (account=%s, high_mem=%v, profile=%s) at %s", inst.hardware, accMeta.Label, inst.highMem, profName, inst.localURL))
	session, hwSpec, err := instCli.Provision(bootCtx, inst.sessionName, inst.hardware, inst.highMem, func(prefix, line string) {
		p.emitLog(inst.id, prefix, line)
	})
	if err != nil {
		return "", startBal, 0, err
	}

	if region, regionLabel := instCli.ReadSessionRegion(session); region != "" {
		inst.mu.Lock()
		inst.region = region
		inst.regionLabel = regionLabel
		inst.mu.Unlock()
		p.emitLog(inst.id, "[colab]", fmt.Sprintf("allocated datacenter region: %s", regionLabel))
		p.notifyChanged()
	}

	cleanupOnFail := true
	defer func() {
		if cleanupOnFail {
			p.stopTunnel(inst)
			sCtx, sCancel := context.WithTimeout(context.Background(), protocol.ShortControlTimeout)
			defer sCancel()
			_ = instCli.Stop(sCtx, session)
		}
	}()

	driveOAuth, err := p.resolveDriveOAuth()
	if err != nil {
		return session, startBal, 0, fmt.Errorf("extract drive oauth failed: %w", err)
	}
	rescueInfo, err := p.resolveRescueCrypt()
	if err != nil {
		return session, startBal, 0, fmt.Errorf("extract rescue crypt failed: %w", err)
	}

	_, activeCkpt, _ := p.models.ResolveBundlesAndModels(profCfg, params.SelectedBundles, params.SelectedModels)
	bootCfg := map[string]any{
		"drive_root":           p.effectiveDriveRoot(),
		"profile":              profName,
		"version":              strings.TrimSpace(params.Version),
		"skip_models":          params.SkipAssets,
		"remote_idle_seconds":  p.effectiveRemoteIdleSeconds(),
		"remote_grace_seconds": p.opts.RemoteGraceSeconds,
		"hard_max_seconds":     p.opts.HardMaxSeconds,
		"watchdog_code":        instCli.WatchdogScript(),
		"model_agent_code":     comfyui.ModelAgentScript(),
		"model_agent_token":    inst.agentToken,
		"model_agent_port":     remoteModelAgentPort,
	}
	if uiWFs := comfyui.LoadUIWorkflowsFromDir(p.host.WorkflowsDir, activeCkpt); len(uiWFs) > 0 {
		bootCfg["ui_workflows"] = uiWFs
	}
	if driveOAuth != nil {
		bootCfg["drive_oauth"] = driveOAuth
	}
	if rescueInfo != nil {
		bootCfg["rescue_drive_dir"] = rescueInfo.RemotePath
		bootCfg["rescue_key_b64"] = rescueInfo.KeyB64
	}
	rawCfg, err := json.MarshalIndent(bootCfg, "", "  ")
	if err != nil {
		return session, startBal, 0, err
	}

	if err := instCli.Upload(bootCtx, session, []colab.UploadItem{
		{RemotePath: "/tmp/gateway_boot.json", Content: string(rawCfg)},
	}); err != nil {
		return session, startBal, 0, err
	}

	envMap := map[string]string{}
	if hf, hfSrc := p.creds.ResolveHFToken(); hf != "" {
		envMap["HF_TOKEN"] = hf
		p.emitLog(inst.id, "[boot]", fmt.Sprintf("HuggingFace token ready (source=%s)", hfSrc))
	}
	if _, err := instCli.Exec(bootCtx, session, comfyui.BootstrapScript(), 600, envMap, "[bootstrap]", func(prefix, line string) {
		p.emitLog(inst.id, prefix, line)
	}); err != nil {
		return session, startBal, 0, err
	}

	instCli = p.applyPortableSSH(instCli)
	spec := instCli.BuildTunnelSpecWithForwards(
		session,
		inst.localURL,
		p.opts.RemotePort,
		colab.PortForward{
			LocalAddr:  fmt.Sprintf("127.0.0.1:%d", inst.agentPort),
			RemotePort: remoteModelAgentPort,
		},
	)
	p.startTunnel(inst, spec)

	client := comfyui.NewClient(spec.LocalURL)
	deadline := time.Now().Add(protocol.TunnelReadyTimeout)
	for time.Now().Before(deadline) {
		if client.Healthy(bootCtx) && p.checkModelAgentHealth(bootCtx, inst.agentURL, inst.agentToken) {
			cleanupOnFail = false
			rate := hwSpec.EstCUPerHour
			rCtx, rCancel := context.WithTimeout(context.Background(), hourlyRateProbeTimeout)
			if info, uErr := p.refreshAccountUsage(rCtx, inst.accountID); uErr == nil && info.HasRate && info.HourlyRate > 0 {
				rate = info.HourlyRate
			}
			rCancel()
			p.emitLog(inst.id, "[ready]", fmt.Sprintf("ComfyUI ready at %s + SSH model agent ready at %s (%s · %s · %s)", spec.LocalURL, inst.agentURL, accMeta.Label, hwSpec.DisplayName, hwSpec.VRAM))
			return session, startBal, rate, nil
		}
		select {
		case <-bootCtx.Done():
			return session, startBal, 0, bootCtx.Err()
		case <-time.After(tunnelHealthPollStep):
		}
	}
	return session, startBal, 0, fmt.Errorf("ComfyUI/model-agent started remotely but %s did not become healthy in time", spec.LocalURL)
}

func (p *Plugin) Stop(ctx context.Context, instanceID, reason string) error {
	p.mu.Lock()
	var targets []*runningInstance
	id := strings.TrimSpace(instanceID)
	if id == "" || strings.EqualFold(id, "all") {
		targets = p.sortedInstancesLocked()
	} else if inst, ok := p.instances[id]; ok {
		targets = []*runningInstance{inst}
	}
	p.mu.Unlock()

	if len(targets) == 0 {
		return nil
	}
	var firstErr error
	for _, inst := range targets {
		if err := p.stopOneInstance(ctx, inst, reason); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (p *Plugin) stopOneInstance(_ context.Context, inst *runningInstance, reason string) error {
	inst.mu.Lock()
	if inst.state == protocol.StateStopped {
		inst.mu.Unlock()
		return nil
	}
	wasStarting := inst.state == protocol.StateStarting
	inst.stopRequested = true
	inst.state = protocol.StateStopping
	bootCancel := inst.bootCancel
	rtCancel := inst.runtimeCancel
	inst.runtimeCancel = nil
	waitCh := inst.startWaitCh
	accountID := inst.accountID
	sessionName := inst.sessionName
	startedAt := inst.startedAt
	startBal := inst.startBalance
	rate := inst.hourlyRate
	inst.mu.Unlock()

	if rtCancel != nil {
		rtCancel()
	}

	p.emitLog(inst.id, "[stop]", fmt.Sprintf("stopping instance (reason=%s)", reason))
	p.notifyChanged()

	if wasStarting && bootCancel != nil {
		bootCancel()
		if waitCh != nil {
			select {
			case <-waitCh:
			case <-time.After(stopStartingWaitTimeout):
			}
		}
		p.stopTunnel(inst)
		p.mu.Lock()
		if cur, ok := p.instances[inst.id]; ok && cur == inst {
			delete(p.instances, inst.id)
		}
		p.mu.Unlock()
		p.notifyChanged()
		return nil
	}

	if p.prefs.AutoSyncOutputs() {
		sCtx, sCancel := context.WithTimeout(context.Background(), protocol.PreStopSyncTimeout)
		if n := p.syncOneOutputs(sCtx, inst); n > 0 {
			p.emitLog(inst.id, "[sync]", fmt.Sprintf("final pre-stop sweep saved %d file(s)", n))
		}
		sCancel()
	} else {
		p.emitLog(inst.id, "[sync]", "auto-sync disabled; skipping pre-stop output sweep")
	}

	p.stopTunnel(inst)

	instCli, _, _, rErr := p.resolveColabClient(accountID)
	if rErr != nil || instCli == nil {
		instCli = p.colabCli
	}
	// Always detach cloud VM release from any incoming HTTP request context so closing/navigating away never leaves a billing orphan.
	stopCtx, cancel := context.WithTimeout(context.Background(), protocol.ShortControlTimeout)
	stopErr := instCli.Stop(stopCtx, sessionName)
	cancel()

	var endBal *float64
	var actualCost *float64
	uCtx, uCancel := context.WithTimeout(context.Background(), usageSnapshotProbeTimeout)
	if info, uErr := p.refreshAccountUsage(uCtx, accountID); uErr == nil && info.HasBalance {
		val := info.Balance
		endBal = &val
		if startBal != nil {
			diff := math.Max(0, math.Round((*startBal-val)*1000)/1000)
			actualCost = &diff
		}
	}
	uCancel()

	endedAt := time.Now()
	var durSec int64
	var estCost float64
	if !startedAt.IsZero() {
		durSec = int64(endedAt.Sub(startedAt).Seconds())
		if rate > 0 {
			estCost = math.Round((rate*(float64(durSec)/3600.0))*1000) / 1000
		}
	}

	inst.mu.Lock()
	inst.state = protocol.StateStopped
	if stopErr != nil {
		inst.lastError = stopErr.Error()
	}
	inst.mu.Unlock()

	p.mu.Lock()
	delete(p.instances, inst.id)
	p.mu.Unlock()

	p.ledger.RecordStopped(inst.id, endedAt.UTC().Format(time.RFC3339), durSec, endBal, estCost, actualCost, reason)
	p.notifyChanged()
	return stopErr
}

func (p *Plugin) startTunnel(inst *runningInstance, spec colab.TunnelSpec) {
	p.stopTunnel(inst)
	tCtx, cancel := context.WithCancel(context.Background())
	inst.mu.Lock()
	inst.tunnelCancel = cancel
	inst.mu.Unlock()

	colab.StartTunnelSupervisor(tCtx, spec, func(alive bool) {
		inst.mu.Lock()
		inst.tunnelAlive = alive
		inst.mu.Unlock()
	}, func(line string) {
		p.emitLog(inst.id, "[tunnel]", line)
	})
}

func (p *Plugin) stopTunnel(inst *runningInstance) {
	inst.mu.Lock()
	cancel := inst.tunnelCancel
	inst.tunnelCancel = nil
	inst.tunnelAlive = false
	inst.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func ptrIfPos(v float64) *float64 {
	if v <= 0 {
		return nil
	}
	cp := v
	return &cp
}

func sanitizeSessionName(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	if b.Len() == 0 {
		return "comfy"
	}
	return b.String()
}

func formatDurationShort(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	m := sec / 60
	s := sec % 60
	if m >= 60 {
		return fmt.Sprintf("%dh %dm", m/60, m%60)
	}
	return fmt.Sprintf("%dm %ds", m, s)
}
