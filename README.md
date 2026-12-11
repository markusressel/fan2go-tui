<h1 align="center">fan2go-tui</h1>
<h4 align="center">Terminal UI for <a href="https://github.com/markusressel/fan2go">fan2go</a>.</h4>

<div align="center">

[![Programming Language](https://img.shields.io/badge/Go-00ADD8?logo=go&logoColor=white)]()
[![Latest Release](https://img.shields.io/github/release/markusressel/fan2go-tui.svg)](https://github.com/markusressel/fan2go-tui/releases)
[![License](https://img.shields.io/badge/license-AGPLv3-blue.svg)](/LICENSE)

![Demo of fan2go-tui](./screenshots/demo.gif)

</div>

# Features

* [x] Visualize detected and configured fans
* [x] Monitor curve values
* [x] Inspect sensor readings
* [x] Show the warnings the daemon detects about fans, sensors and curves (e.g. a fan that doesn't react to PWM), with
  their count in the header (needs a fan2go version with the warnings API)
* [x] Remembers the shown page, the selected fan, curve and sensor of each fan2go daemon and whether the shortcuts
  are hidden between runs (in `~/.local/state/fan2go-tui/state.json`). `--fresh` (or `ui.restoreSession: false` in
  the configuration) starts on the first page instead.

# How to use

> **Note:**
> fan2go-tui depends on the API of the [fan2go](https://github.com/markusressel/fan2go) daemon.

### How fan2go-tui gets its data

fan2go-tui connects to the event stream of the fan2go API (`GET /stream/`, the push API). The daemon sends everything
once (a snapshot), the values it recorded during the last 15 minutes (its history), then the current values of all
fans, curves and sensors once per control cycle (`fanController.adjustmentTickRate`, 200ms by default), and changes of
the fans and of the warnings as they happen. The info panels show the state of the controller of each fan.

* The graphs keep the values of the last 15 minutes. Each column of a graph is the mean of the values in a time span,
  shown in the header (`- 500ms/col +`): `+` zooms in (down to 200ms per column), `-` zooms out (up to 30s per column,
  the whole 15 minutes in 30 columns). Zooming is instant and keeps all values. Times without values (e.g. while
  fan2go-tui was not connected; the daemon records only while a client is connected) are gaps in the graphs.
* Values a fan, sensor or curve doesn't have (e.g. the RPM of a fan without RPM sensor, the target PWM of a fan fan2go
  doesn't control) are gaps in the graphs and `—` in the info panel, not 0. The marker and the trail on the RPM curve
  of a fan use its target PWM value (before the `pwmMap`, like the curve), or its raw PWM value where the daemon has
  no target (fan2go before 1.0, a fan fan2go doesn't control).
* The push API needs the fan2go release that includes it. With an older daemon (no `/stream/`), fan2go-tui falls back
  to polling the REST API (`/fan`, `/curve`, `/sensor`, `/warnings`, `/controller`) every `ui.updateInterval` (500ms
  by default). It remembers that until it is restarted, and tries the event stream again every 5 minutes. Polling understands the REST
  API of fan2go 0.16 and of 1.0. The history
  of the daemon is only shown with the push API, controller states only with the push API or `/controller`.
* When the connection is lost (e.g. the daemon restarts or reloads its config), fan2go-tui shows it in the header and
  reconnects after 0.5s, doubling the delay up to 5s. The graphs keep their values across reconnects, and the history
  of the daemon fills the time in between. With the push API, after a config reload, a fan keeps its RPM curve and PWM limits until the
  daemon has loaded them again (a few seconds).

## Installation

### Arch Linux ![](https://img.shields.io/badge/Arch_Linux-1793D1?logo=arch-linux&logoColor=white)

Stable releases:

```shell
yay -S fan2go-tui
```

Development version, built from the latest `main`. It contains unreleased changes, including breaking ones:

```shell
yay -S fan2go-tui-git
```

Both packages print upgrade notes when an update contains breaking changes. The full notes for every version are on
the [releases page](https://github.com/markusressel/fan2go-tui/releases).

<details>
<summary>Community Maintained Packages</summary>

### Gentoo ![Gentoo](https://img.shields.io/badge/Gentoo-%2354487A.svg?logo=gentoo&logoColor=white)

Enable the repository as read in [Project:GURU/Information for End Users](https://wiki.gentoo.org/wiki/Project:GURU/Information_for_End_Users) then emerge the package:

```sh
emerge --ask sys-power/fan2go-tui
```

</details>

### Manual

Compile yourself:

```shell
git clone https://github.com/markusressel/fan2go-tui.git
cd fan2go-tui
make build
sudo cp ./bin/fan2go-tui /usr/bin/fan2go-tui
sudo chmod ug+x /usr/bin/fan2go-tui
```

## Demo Mode

To preview or test `fan2go-tui` without a running `fan2go` daemon on physical hardware, start the demo simulation server:

```shell
fan2go-tui demo
```

This starts a mock server simulating realistic, dynamic sensor temperatures, curve evaluations, and fan responses. It
serves the REST routes (`/fan`, `/curve`, `/sensor`, `/warnings`, `/controller`) and the event stream (`/stream/`) of the fan2go API. You can then connect to it by running `fan2go-tui` in another terminal, or launch both server and UI together:

```shell
fan2go-tui demo --ui
```

## Configuration

### fan2go (daemon)

Open the configuration of [fan2go](https://github.com/markusressel/fan2go) and enable the api:

```yaml
api:
  enabled: true
```

### fan2go-tui

> **Note:**
> The configuration is optional and sane defaults will be used if omitted.

Then configure fan2go-tui by creating a YAML configuration file in **one** of the following locations:

* `/etc/fan2go-tui/fan2go-tui.yaml` (recommended)
* `/home/<user>/.config/fan2go-tui/fan2go-tui.yaml`
* `./fan2go-tui.yaml`

```shell
mkdir -p ~/.config/fan2go-tui
nano ~/.config/fan2go-tui/fan2go-tui.yaml
```

### Example

An example configuration file including more detailed documentation can be found
in [fan2go-tui.yaml](/fan2go-tui.yaml).

# Dependencies

See [go.mod](go.mod)

# License

```
fan2go-tui
Copyright (C) 2023  Markus Ressel

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published
by the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/>.
```
