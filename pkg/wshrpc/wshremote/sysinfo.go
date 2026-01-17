// Copyright 2025, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

package wshremote

import (
	"context"
	"log"
	"math/rand"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/wavetermdev/waveterm/pkg/wps"
	"github.com/wavetermdev/waveterm/pkg/wshrpc"
	"github.com/wavetermdev/waveterm/pkg/wshrpc/wshclient"
	"github.com/wavetermdev/waveterm/pkg/wshutil"
)

const BYTES_PER_GB = 1073741824

func getCpuData(values map[string]float64) {
	percentArr, err := cpu.Percent(0, false)
	if err != nil {
		return
	}
	if len(percentArr) > 0 {
		values[wshrpc.TimeSeries_Cpu] = percentArr[0]
	}
	percentArr, err = cpu.Percent(0, true)
	if err != nil {
		return
	}
	for idx, percent := range percentArr {
		values[wshrpc.TimeSeries_Cpu+":"+strconv.Itoa(idx)] = percent
	}
}

func getMemData(values map[string]float64) {
	memData, err := mem.VirtualMemory()
	if err != nil {
		return
	}
	values["mem:total"] = float64(memData.Total) / BYTES_PER_GB
	values["mem:available"] = float64(memData.Available) / BYTES_PER_GB
	values["mem:used"] = float64(memData.Used) / BYTES_PER_GB
	values["mem:free"] = float64(memData.Free) / BYTES_PER_GB
}

func getGpuData(values map[string]float64) {
	// For macOS testing: Generate mock data since obtaining real GPU usage requires sudo/complex APIs
	if runtime.GOOS == "darwin" {
		// Generate a random value between 0 and 100
		values[wshrpc.TimeSeries_Gpu] = rand.Float64() * 100
		// Mock GPU memory data (in MB)
		values["gpu:mem:used"] = 256 + rand.Float64()*512  // 256-768 MB used
		values["gpu:mem:total"] = 2048                      // 2GB total
		values["gpu:0:mem:used"] = 256 + rand.Float64()*512
		values["gpu:0:mem:total"] = 2048
		return
	}

	// Try nvidia-smi for GPU utilization
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	output, err := exec.CommandContext(
		ctx,
		"nvidia-smi",
		"--query-gpu=utilization.gpu,memory.used,memory.total",
		"--format=csv,noheader,nounits",
	).Output()
	if err != nil {
		// Fallback for older nvidia-smi that doesn't support nounits
		ctxFallback, cancelFallback := context.WithTimeout(context.Background(), 800*time.Millisecond)
		defer cancelFallback()
		output, err = exec.CommandContext(
			ctxFallback,
			"nvidia-smi",
			"--query-gpu=utilization.gpu,memory.used,memory.total",
			"--format=csv,noheader",
		).Output()
		if err != nil {
			return
		}
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var totalUtil float64
	utilCount := 0
	var totalMemUsed, totalMemTotal float64
	memCount := 0
	for idx, line := range lines {
		parts := strings.Split(line, ",")
		if len(parts) < 3 {
			continue
		}
		gpuUtil, okUtil := parseNvidiaNumber(parts[0])
		if okUtil {
			key := wshrpc.TimeSeries_Gpu + ":" + strconv.Itoa(idx)
			values[key] = gpuUtil
			totalUtil += gpuUtil
			utilCount++
		}
		memUsed, ok1 := parseNvidiaNumber(parts[1])
		memTotal, ok2 := parseNvidiaNumber(parts[2])
		if ok1 && ok2 {
			// Per-GPU memory data
			values["gpu:"+strconv.Itoa(idx)+":mem:used"] = memUsed
			values["gpu:"+strconv.Itoa(idx)+":mem:total"] = memTotal
			totalMemUsed += memUsed
			totalMemTotal += memTotal
			memCount++
		}
	}
	if utilCount > 0 {
		values[wshrpc.TimeSeries_Gpu] = totalUtil / float64(utilCount)
	}
	// Aggregate memory data
	if memCount > 0 {
		values["gpu:mem:used"] = totalMemUsed
		values["gpu:mem:total"] = totalMemTotal
	}
}

func parseNvidiaNumber(raw string) (float64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "N/A") {
		return 0, false
	}
	var b strings.Builder
	for _, r := range trimmed {
		if (r >= '0' && r <= '9') || r == '.' {
			b.WriteRune(r)
		}
	}
	cleaned := b.String()
	if cleaned == "" {
		return 0, false
	}
	val, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, false
	}
	return val, true
}

func generateSingleServerData(client *wshutil.WshRpc, connName string) {
	now := time.Now()
	values := make(map[string]float64)
	getCpuData(values)
	getMemData(values)
	getGpuData(values)
	tsData := wshrpc.TimeSeriesData{Ts: now.UnixMilli(), Values: values}
	event := wps.WaveEvent{
		Event:   wps.Event_SysInfo,
		Scopes:  []string{connName},
		Data:    tsData,
		Persist: 1024,
	}
	wshclient.EventPublishCommand(client, event, &wshrpc.RpcOpts{NoResponse: true})
}

func RunSysInfoLoop(client *wshutil.WshRpc, connName string) {
	defer func() {
		log.Printf("sysinfo loop ended conn:%s\n", connName)
	}()
	for {
		generateSingleServerData(client, connName)
		time.Sleep(1 * time.Second)
	}
}
