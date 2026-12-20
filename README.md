
# Serial Plotter

![Demo](./documentation/gifs/Screencast.gif)

## Purpose

The arduino serial plotter for the newer versions have had a sever regression including:
 - Allowing only 50 datapoints to be displayed compared to the previous 200
 - Not releasing the serial port resources when the serial plotter is closed
 - Not storing the board type and baud as a user preference

I use the serial plotter when helping write and debug arduino scripts and with the new arduino IDE I spend a lot of time on repetitive steps. I also would like more than 50 data points displayed at a time. This application is to help overcome this downfalls. 

## Features
 - Long captures fit the plot width while preserving peaks and dips. CSV includes every captured sample.
   - Each **Start** keeps earlier readings and begins a separate trace. Dividers mark capture boundaries and labels identify the signals where space permits. **Clear** removes the previous traces.
   - Switch from **Full capture** to **Latest samples** and enter a sample count to zoom into the end of a capture. The axes use that window and keep the original sample indices.
   - On desktop, choose a folder and file name to export. An existing local CSV is replaced after the temporary file is written and closed successfully.
   - Select **CSV elapsed time** before saving to add `elapsed_s` to the export. The app measures seconds from the first sample after opening the app or clearing the plot, including pauses across Stop and Start. The time reflects when the app received each decoded sample.
 - Serial port resource is released when the application is not graphing (allowing other applications to upload)
 - Mobile friendly -- this allows you to view the serial data from an arduino with your phone instead of dragging a laptop around!
 - Filtering functions -- apply causal filters to help with data plotted from noisy sensors
   - Simple Moving Average uses the latest three incoming samples, or fewer during startup. Clear and Start reset the filter window.

## Serial input

Use **Refresh Ports** in the serial settings after plugging in or reconnecting a board. The saved port is selected again when it appears in the list. Stop a serial capture before refreshing.

Send one sample per line, such as `Temperature:-2.5`. Both LF and CRLF line endings work, and values can use scientific notation. For comma-separated fields such as `RandomWalk:17,Ramp:4`, type `Ramp` in **Signal name** before starting, or choose a name discovered during an earlier capture. The selected name is case-sensitive and stays fixed during the capture, even if the fields change order. Lines with a missing or invalid value for that name add no points.

Leave **Signal name** blank to plot the first field of each line. Invalid samples and lines longer than 4096 bytes, including the line ending, are skipped.

To compare two signals, choose distinct names in **Signal name** and **Second signal** before starting. The traces share a Y-axis and a frame index. Each line with a finite labeled value advances the index, and a missing or invalid selected value leaves a gap in that trace. Filters run independently for each signal. CSVs containing comparison frames add a `value_2` column and leave missing values blank.

During a serial capture, the status shows whether bytes are arriving and how the latest complete line was handled. A line with other valid signals but no selected name counts as missing. In single-signal mode, an invalid value for the selected name counts as malformed. In comparison mode, a partial frame counts as both a sample and a frame with a missing signal. The status reports silence after two seconds without bytes, and the totals restart on each **Start**.

## Development

### Building and Running

`go run .`

### Building an android APK

Download and install android-studio. If you do not want to download the full android studio IDE then just download the [NDK](https://developer.android.com/ndk/downloads). Make sure the `ANDROID_HOME` and `ANDROID_NDK_HOME` environment variables are set to the correct locations. The default install paths are below:

```bash
# Android studio NDK variables
export ANDROID_HOME=$HOME/Android/Sdk
export ANDROID_NDK_HOME=$HOME/Android/Sdk/ndk/29.0.13599879
```

> Note make sure to update the ndk version to the version you have downloaded

Finally run:

```bash
./build-android.sh
```

This will create a _Serial_Plotter.apk_ that can be installed on an android device or emulator.

## Future ideas
 - [ ] serial plotter allows you to save data
 - [ ] serial plotter mobile app
 - [ ] serial plotter + uC project for DIY sensors
 - [ ] allow multiple data inputs
 - [ ] add gauges for one dimensional values
 - [ ] add raw value displays for things measurements like temperature
 - [ ] add more filters
 - [ ] make channel triggers so plot resets on rising/falling signal for periodic inputs


## Items that need done but aren't quite bugs
 - [x] rename pseudo source to dummy source
 - [x] rename pseudo.Transform to pseudo.Function
 - [x] Add clear button to reset data
 - [x] Have selected options persist when re-opening application (using fyne preferences)
 - [ ] Create custom icon instead of using arduinos icon


## Bugs to fix
 - [x] Fix Y axis display when the data range is zero
 - [x] Don't let the user press start twice
 - [x] Follow the active Fyne theme for graph colors
 - [x] Gracefully handle serial port errors if port can't be opened
 - [x] Release the serial port on Stop or read failure, even if no complete sample arrives

