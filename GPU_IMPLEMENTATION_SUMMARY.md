# WaveTerm GPU Widget Implementation Summary

## 1. Overview
The goal of this modification was to extend the existing **System Info (Sysinfo)** widget in WaveTerm to support **GPU Usage** monitoring with **real-time memory display**. Originally, the widget only supported CPU and Memory metrics.

This implementation allows users to view real-time GPU utilization graphs alongside CPU and Memory metrics, with dynamic memory usage overlay (e.g., "10MB / 24.0GB") on each GPU graph.

## 2. Modifications

### 2.1 Backend (Go)
**File:** `pkg/wshrpc/wshremote/sysinfo.go`

*   **Added `getGpuData` function**:
    *   Implements logic to fetch GPU utilization **and memory usage** in a single query.
    *   **Linux/Standard**: Executes `nvidia-smi --query-gpu=utilization.gpu,memory.used,memory.total` to get real Nvidia GPU usage and memory.
    *   Includes 800ms timeout to prevent hanging when nvidia-smi is unresponsive.
    *   Added `parseNvidiaNumber` helper function to robustly parse nvidia-smi output (handles units like MiB, spaces, and N/A values).
    *   **macOS (Testing)**: Generates **Mock Data** (random values) to verify the end-to-end pipeline on Mac dev environments.
*   **Data Keys**:
    *   `gpu` - Aggregate GPU utilization (average)
    *   `gpu:0`, `gpu:1`, ... - Per-GPU utilization percentage
    *   `gpu:mem:used`, `gpu:mem:total` - Aggregate memory (MB)
    *   `gpu:0:mem:used`, `gpu:0:mem:total`, ... - Per-GPU memory (MB)
*   **Updated `generateSingleServerData`**:
    *   Added call to `getGpuData(values)` to inject GPU metrics into the `sysinfo` event stream.

### 2.2 Shared Types (Go)
**File:** `pkg/wshrpc/wshrpctypes.go`

*   Added constant `TimeSeries_Gpu = "gpu"` to standardize the data key.

### 2.3 Frontend (TypeScript/React)
**File:** `frontend/app/view/sysinfo/sysinfo.tsx`

*   **Metadata**: Added `defaultGpuMeta` to define the graph styling (Color: `#76b900` - Nvidia Green).
*   **Plot Logic**:
    *   Updated `PlotTypes` object to include:
        *   `"GPU"`: Shows aggregate/single GPU utilization.
        *   `"All GPU"`: Shows individual GPU utilization graphs (uses regex `/^gpu:\d+$/` to filter only GPU utilization keys, excluding memory keys).
*   **Memory Display**:
    *   Added `formatMemorySize(mb)` helper function to format memory size (auto-converts MB to GB when >= 1024).
    *   Added `getGpuMemoryInfo(plotData, yval)` function to extract memory info for the corresponding GPU.
    *   Modified `SingleLinePlot` component to display a **real-time memory overlay** (e.g., "10MB / 24.0GB") in the top-right corner of each GPU graph.
    *   Memory overlay uses **responsive sizing** - font size and position scale proportionally with the plot dimensions.
*   **Initialization**: Updated `DefaultPlotMeta` to register default metadata for up to 32 GPU cores.

### 2.4 Build Configuration
**File:** `package.json`

*   **Issue Resolving**: Encountered `JavaScript heap out of memory` during the build process.
*   **Fix**: Modified `build:dev` and `build:prod` scripts to increase Node.js memory limit:
    ```json
    "build:prod": "NODE_OPTIONS='--max-old-space-size=4096' electron-vite build --mode production"
    ```

## 3. How to Build & Install

To compile the Modified WaveTerm version on macOS:

1.  **Prerequisites**: Ensure Go 1.22+, Node.js 22 (LTS), and `task` are installed.
2.  **Initialize**:
    ```bash
    task init
    ```
3.  **Build & Package**:
    ```bash
    task package
    ```
4.  **Install**:
    *   Navigate to the `make/` directory.
    *   Open the generated `.dmg` file.
    *   Drag **Wave** to `Applications`.

## 4. Usage

1.  Open WaveTerm.
2.  Connect to a local session (Mac Mock Data) or a remote Linux server (Real Nvidia Data).
3.  Locate the System Info widget (or create a new one).
4.  **Right-click** on the widget.
5.  Select **Plot Type** -> **GPU** (or **All GPU**).
6.  The green GPU utilization graph should now appear, with **memory usage** displayed in the top-right corner of each graph (e.g., "10MB / 24.0GB").

## 5. Updating Remote Server wsh

When you modify the backend code (`sysinfo.go`), you must update the `wsh` binary on remote servers:

1.  **Rebuild wsh**:
    ```bash
    task build:wsh
    ```

2.  **Upload to remote server** (replace with your server IP):
    ```bash
    scp /path/to/waveterm/dist/bin/wsh-VERSION-linux.x64 root@YOUR_SERVER:/tmp/wsh
    ```

3.  **On the remote server**, replace the existing wsh:
    ```bash
    chmod +x /tmp/wsh
    mv /tmp/wsh ~/.waveterm/bin/wsh
    ```

4.  **Disconnect and reconnect** the remote connection in WaveTerm.

## 6. Architecture Note

WaveTerm uses a **client-agent architecture** for remote monitoring:

```
┌─────────────────────┐         SSH          ┌─────────────────────────┐
│  WaveTerm (Local)   │◄────────────────────►│  Remote Server          │
│  - UI Rendering     │                      │  - wsh agent            │
│  - Frontend code    │                      │  - Runs nvidia-smi      │
│                     │                      │  - Collects metrics     │
└─────────────────────┘                      └─────────────────────────┘
```

The `wsh` (Wave Shell) agent runs on remote servers to collect system information locally and stream it back to the WaveTerm client.
