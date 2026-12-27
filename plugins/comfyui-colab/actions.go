package comfyuicolab

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"colab-comfyui-cp-plugin/internal/protocol"
	"colab-comfyui-cp-plugin/internal/watchdog"
	"colab-comfyui-cp-plugin/modules/colab"
	"colab-comfyui-cp-plugin/modules/comfyui"
)

func (p *Plugin) Invoke(ctx context.Context, action string, req protocol.ActionRequest) (protocol.ActionResponse, error) {
	start := time.Now()
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "usage":
		info, err := p.refreshUsage(ctx)
		if err != nil {
			return protocol.ActionResponse{}, err
		}
		b, _ := json.Marshal(info)
		return protocol.ActionResponse{PluginID: p.id, Action: "usage", DurationMs: time.Since(start).Milliseconds(), Data: b}, nil
	case "drive-scan":
		snap, err := p.runDriveScan(ctx)
		if err != nil {
			return protocol.ActionResponse{}, err
		}
		b, _ := json.Marshal(snap)
		return protocol.ActionResponse{PluginID: p.id, Action: "drive-scan", DurationMs: time.Since(start).Milliseconds(), Data: b}, nil
	case "rescue":
		res, err := p.runEncryptedRescue(ctx)
		if err != nil {
			return protocol.ActionResponse{}, err
		}
		b, _ := json.Marshal(res)
		return protocol.ActionResponse{PluginID: p.id, Action: "rescue", DurationMs: time.Since(start).Milliseconds(), Data: b}, nil
	case "build-assets":
		var bp BuildAssetsParams
		if len(req.Params) > 0 {
			if err := json.Unmarshal(req.Params, &bp); err != nil {
				return protocol.ActionResponse{}, err
			}
		}
		out, err := p.runBuildAssets(ctx, bp)
		if err != nil {
			return protocol.ActionResponse{}, err
		}
		b, _ := json.Marshal(map[string]any{"status": "ok", "output": out})
		return protocol.ActionResponse{PluginID: p.id, Action: "build-assets", DurationMs: time.Since(start).Milliseconds(), Data: b}, nil
	case "pull-models":
		return p.runPullModelsAction(req, start)
	case "generate", "run-workflow":
		return p.runGenerateAction(ctx, action, req, start)
	default:
		return protocol.ActionResponse{}, fmt.Errorf("unsupported action %q", action)
	}
}

func (p *Plugin) runGenerateAction(ctx context.Context, action string, req protocol.ActionRequest, started time.Time) (protocol.ActionResponse, error) {
	var gp comfyui.GenerateParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &gp); err != nil {
			return protocol.ActionResponse{}, fmt.Errorf("decode %s params: %w", action, err)
		}
	}
	instSum, err := p.Start(ctx, protocol.StartRequest{InstanceID: req.InstanceID})
	if err != nil {
		return protocol.ActionResponse{}, err
	}

	p.mu.Lock()
	inst := p.instances[instSum.ID]
	p.mu.Unlock()
	if inst == nil {
		return protocol.ActionResponse{}, fmt.Errorf("instance %q unavailable", instSum.ID)
	}

	inst.mu.Lock()
	inst.activeJobs++
	inst.lastActivityAt = time.Now()
	localURL := inst.localURL
	profName := inst.profile
	sessionName := inst.sessionName
	instAccountID := inst.accountID
	inst.mu.Unlock()
	defer func() {
		inst.mu.Lock()
		inst.activeJobs--
		inst.lastActivityAt = time.Now()
		inst.mu.Unlock()
	}()

	_, profCfg, _ := p.resolveProfile(profName)
	client := comfyui.NewClient(localURL)

	wf, err := p.buildGenerateWorkflow(ctx, action, gp, profCfg, client)
	if err != nil {
		return protocol.ActionResponse{}, err
	}

	promptID, err := client.SubmitPrompt(ctx, wf)
	if err != nil {
		return protocol.ActionResponse{}, err
	}
	files, err := client.WaitForOutputs(ctx, promptID)
	if err != nil {
		return protocol.ActionResponse{}, err
	}

	var artifacts []protocol.ArtifactInfo
	for _, f := range files {
		key := promptID + ":" + f.Subfolder + "/" + f.Filename
		art, dErr := client.DownloadOutput(ctx, key, f, p.host.OutputDir)
		if dErr != nil {
			return protocol.ActionResponse{}, fmt.Errorf("download output %s failed: %w", f.Filename, dErr)
		}
		inst.syncMu.Lock()
		inst.syncedKeys[key] = struct{}{}
		inst.syncMu.Unlock()
		artifacts = append(artifacts, protocol.ArtifactInfo{
			Filename:   art.Filename,
			LocalPath:  art.LocalPath,
			DownloadEP: art.DownloadEP,
			SizeBytes:  art.SizeBytes,
		})
		if !gp.KeepRemoteCopy {
			remoteRel := path.Clean(path.Join(f.Subfolder, f.Filename))
			if !strings.HasPrefix(remoteRel, "..") {
				rmCli, _, _, rErr := p.resolveColabClient(instAccountID)
				if rErr != nil || rmCli == nil {
					rmCli = p.colabCli
				}
				rmCtx, rmCancel := context.WithTimeout(context.Background(), protocol.ShortControlTimeout)
				_ = rmCli.DeleteRemoteFile(rmCtx, sessionName, "/content/ComfyUI/output/"+remoteRel)
				rmCancel()
			}
		}
	}

	data, _ := json.Marshal(map[string]any{"prompt_id": promptID})
	return protocol.ActionResponse{
		PluginID:   p.id,
		InstanceID: instSum.ID,
		Action:     action,
		DurationMs: time.Since(started).Milliseconds(),
		Data:       data,
		Artifacts:  artifacts,
	}, nil
}

func (p *Plugin) buildGenerateWorkflow(ctx context.Context, action string, gp comfyui.GenerateParams, profCfg comfyui.ProfileOptions, client *comfyui.Client) (map[string]any, error) {
	if action == "run-workflow" {
		return comfyui.LoadExplicitWorkflow(gp, p.host.WorkflowsDir)
	}
	baseWF, err := comfyui.LoadBaseSDXLWorkflow(p.host.WorkflowsDir)
	if err != nil {
		return nil, err
	}
	fallbackCkpt := profCfg.DefaultCheckpoint
	if strings.TrimSpace(gp.Checkpoint) == "" {
		if ckpts, cErr := client.ListCheckpoints(ctx); cErr == nil && len(ckpts) > 0 {
			fallbackCkpt = ckpts[0]
		}
	}
	return comfyui.BuildSDXLWorkflow(baseWF, gp, fallbackCkpt)
}

func (p *Plugin) runBuildAssets(_ context.Context, req BuildAssetsParams) (string, error) {
	buildCtx, cancel := p.detachedContext(protocol.BuildAssetsTimeout)
	defer cancel()

	profName, _, err := p.resolveProfile(req.Profile)
	if err != nil {
		return "", err
	}
	driveOAuth, err := p.resolveDriveOAuth()
	if err != nil {
		return "", fmt.Errorf("extract drive oauth failed: %w", err)
	}
	if driveOAuth == nil {
		return "", fmt.Errorf("未配置 Google Drive 凭证，请先在「模型与网盘 → Google Drive 整合包」中一键导入或手动配置")
	}
	keep := req.KeepVersions
	if keep <= 0 {
		keep = p.opts.KeepVersions
	}
	modelSubdir, err := comfyui.NormalizeSubdir(req.ModelSubdir)
	if err != nil {
		return "", err
	}
	workflowsMap, err := collectBuildWorkflows(req.Workflows, req.WorkflowFiles)
	if err != nil {
		return "", err
	}
	cfgPayload := map[string]any{
		"drive_root":        p.effectiveDriveRoot(),
		"profile":           profName,
		"version":           strings.TrimSpace(req.Version),
		"pack_env":          req.PackEnv,
		"incremental":       req.Incremental,
		"custom_nodes":      req.CustomNodes,
		"workflows":         workflowsMap,
		"replace_workflows": req.ReplaceWorkflows,
		"keep_versions":     keep,
		"skip_smoke_check":  req.SkipSmokeCheck,
		"model_url":         strings.TrimSpace(req.ModelURL),
		"model_filename":    strings.TrimSpace(req.ModelFilename),
		"model_subdir":      modelSubdir,
		"drive_oauth":       driveOAuth,
	}
	rawCfg, err := json.MarshalIndent(cfgPayload, "", "  ")
	if err != nil {
		return "", err
	}
	hw := strings.TrimSpace(req.Hardware)
	if hw == "" {
		hw = "CPU"
	}
	buildCli, _, _, err := p.resolveColabClient(req.AccountID)
	if err != nil {
		return "", err
	}
	session, _, err := buildCli.Provision(buildCtx, p.opts.SessionName+"-build", hw, req.HighMem, func(prefix, line string) {
		p.emitLog("build", prefix, line)
	})
	if err != nil {
		return "", err
	}
	defer func() {
		sCtx, sCancel := context.WithTimeout(context.Background(), protocol.ShortControlTimeout)
		defer sCancel()
		_ = buildCli.Stop(sCtx, session)
	}()

	if err := buildCli.Upload(buildCtx, session, []colab.UploadItem{
		{RemotePath: "/tmp/build_assets_cfg.json", Content: string(rawCfg)},
	}); err != nil {
		return "", err
	}
	buildEnv := map[string]string{}
	if hf, _ := p.creds.ResolveHFToken(); hf != "" {
		buildEnv["HF_TOKEN"] = hf
	}
	return buildCli.Exec(buildCtx, session, comfyui.BuildAssetsScript(), int(protocol.BuildAssetsTimeout.Seconds()), buildEnv, "[build-assets]", func(prefix, line string) {
		p.emitLog("build", prefix, line)
	})
}

func (p *Plugin) runSupervision(ctx context.Context) {
	wdTicker := time.NewTicker(protocol.WatchdogInterval)
	defer wdTicker.Stop()
	syncTicker := time.NewTicker(protocol.OutputSyncInterval)
	defer syncTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-syncTicker.C:
			p.mu.Lock()
			insts := p.sortedInstancesLocked()
			p.mu.Unlock()
			if len(insts) == 0 {
				continue
			}
			if p.prefs.AutoSyncOutputs() {
				for _, inst := range insts {
					inst.mu.Lock()
					ready := inst.state == protocol.StateReady
					inst.mu.Unlock()
					if ready {
						p.syncOneOutputs(ctx, inst)
					}
				}
			}
			p.notifyChanged()
		case <-wdTicker.C:
			p.watchdogTickAll(ctx)
		}
	}
}

func (p *Plugin) watchdogTickAll(ctx context.Context) {
	p.mu.Lock()
	insts := p.sortedInstancesLocked()
	p.mu.Unlock()

	for _, inst := range insts {
		inst.mu.Lock()
		if inst.state != protocol.StateReady {
			inst.mu.Unlock()
			continue
		}
		localURL := inst.localURL
		startedAt := inst.startedAt
		lastAct := inst.lastActivityAt
		activeJobs := inst.activeJobs
		inst.mu.Unlock()

		busy := p.hasActiveModelDownloads(inst)
		if busy {
			inst.mu.Lock()
			inst.lastActivityAt = time.Now()
			lastAct = inst.lastActivityAt
			inst.mu.Unlock()
		}
		if !busy && localURL != "" {
			client := comfyui.NewClient(localURL)
			if b, err := client.QueueBusy(ctx); err == nil && b {
				busy = true
				inst.mu.Lock()
				inst.lastActivityAt = time.Now()
				lastAct = inst.lastActivityAt
				inst.mu.Unlock()
			} else if pid, hErr := client.LatestHistoryPromptID(ctx); hErr == nil && pid != "" {
				inst.mu.Lock()
				if inst.lastComfyPromptID != "" && pid != inst.lastComfyPromptID {
					inst.lastActivityAt = time.Now()
					lastAct = inst.lastActivityAt
				}
				inst.lastComfyPromptID = pid
				inst.mu.Unlock()
			}
		}

		action := watchdog.Evaluate(
			watchdog.Snapshot{
				StartedAt:      startedAt,
				LastActivityAt: lastAct,
				Now:            time.Now(),
				QueueBusy:      busy,
				ActiveJobs:     activeJobs,
			},
			watchdog.Policy{
				IdleTimeout: time.Duration(p.effectiveLocalIdleSeconds()) * time.Second,
				HardMax:     time.Duration(p.opts.HardMaxSeconds) * time.Second,
			},
		)
		if action == watchdog.ActionIdleStop || action == watchdog.ActionHardStop {
			p.emitLog(inst.id, "[watchdog]", fmt.Sprintf("triggering %s", action))
			if err := p.stopOneInstance(ctx, inst, string(action)); err != nil {
				p.emitLog(inst.id, "[watchdog]", fmt.Sprintf("stop error: %v", err))
			}
		}
	}
}

func (p *Plugin) syncOneOutputs(ctx context.Context, inst *runningInstance) int {
	inst.mu.Lock()
	localURL := inst.localURL
	inst.mu.Unlock()
	if localURL == "" {
		return 0
	}

	inst.syncMu.Lock()
	defer inst.syncMu.Unlock()
	client := comfyui.NewClient(localURL)
	entries, err := client.ListHistoryOutputs(ctx)
	if err != nil || len(entries) == 0 {
		return 0
	}
	pulled := 0
	for _, e := range entries {
		key := e.PromptID + ":" + e.File.Subfolder + "/" + e.File.Filename
		if _, seen := inst.syncedKeys[key]; seen {
			continue
		}
		art, dErr := client.DownloadOutput(ctx, key, e.File, p.host.OutputDir)
		if dErr != nil {
			continue
		}
		inst.syncedKeys[key] = struct{}{}
		pulled++
		p.emitLog(inst.id, "[sync]", fmt.Sprintf("auto-saved %s (%d bytes)", art.Filename, art.SizeBytes))
		if p.host.Events != nil {
			p.host.Events.EmitEvent("artifact.synced", map[string]any{
				"plugin_id":   p.id,
				"instance_id": inst.id,
				"filename":    art.Filename,
				"size_bytes":  art.SizeBytes,
				"download_ep": art.DownloadEP,
			})
		}
	}
	if pulled > 0 {
		inst.mu.Lock()
		inst.lastActivityAt = time.Now()
		inst.mu.Unlock()
	}
	return pulled
}

func validateWorkflowFilename(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("workflow filename cannot be empty")
	}
	if strings.ContainsAny(name, `/\:`) || strings.Contains(name, "..") || name == "." {
		return "", fmt.Errorf("unsafe workflow filename %q (must be a plain .json basename)", raw)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("unsafe workflow filename %q (contains control characters)", raw)
		}
	}
	if !strings.HasSuffix(strings.ToLower(name), ".json") {
		return "", fmt.Errorf("workflow filename %q must end with .json", raw)
	}
	return name, nil
}

func collectBuildWorkflows(inline map[string]string, filePaths []string) (map[string]string, error) {
	if len(inline) == 0 && len(filePaths) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(inline)+len(filePaths))
	for _, fp := range filePaths {
		cleanPath := strings.TrimSpace(fp)
		if cleanPath == "" {
			continue
		}
		name, err := validateWorkflowFilename(filepath.Base(cleanPath))
		if err != nil {
			return nil, err
		}
		raw, err := os.ReadFile(cleanPath)
		if err != nil {
			return nil, fmt.Errorf("read workflow file %q: %w", cleanPath, err)
		}
		trimmed := bytesTrimBOM(raw)
		if !json.Valid(trimmed) {
			return nil, fmt.Errorf("workflow file %q does not contain valid JSON", cleanPath)
		}
		out[name] = string(trimmed)
	}
	inlineKeys := make([]string, 0, len(inline))
	for k := range inline {
		inlineKeys = append(inlineKeys, k)
	}
	sort.Strings(inlineKeys)
	for _, rawName := range inlineKeys {
		name, err := validateWorkflowFilename(rawName)
		if err != nil {
			return nil, err
		}
		content := strings.TrimSpace(inline[rawName])
		if !json.Valid([]byte(content)) {
			return nil, fmt.Errorf("inline workflow %q does not contain valid JSON", name)
		}
		out[name] = content
	}
	return out, nil
}

func bytesTrimBOM(b []byte) []byte {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		return b[3:]
	}
	return b
}
