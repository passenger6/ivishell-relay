# ivishell relay

[ivishell.dev](https://ivishell.dev) runs Android Automotive OS (AAOS) in your browser. A web page cannot open
network connections of its own, so the car in the page has no internet, and your adb cannot reach it.

The relay is a small program you run on your own computer. It gives the car in the page:

- **the internet**, through your own connection, and
- **adb**: `adb connect 127.0.0.1:5555` on your computer reaches the car, for `adb install`, `adb shell` and Android Studio.

Nothing goes through our servers. The relay listens on `127.0.0.1` only, so no other computer can use it.

## Run it

macOS and Linux:

```sh
curl -fsSL https://github.com/passenger6/ivishell-relay/releases/latest/download/relay.sh | sh
```

Windows (PowerShell):

```powershell
irm https://github.com/passenger6/ivishell-relay/releases/latest/download/relay.ps1 | iex
```

Then open [ivishell.dev](https://ivishell.dev) and start the car. The page finds the relay by itself.
Stop it with Ctrl+C. To give the car only one of the two, run `... | sh -s internet` or `... | sh -s adb`.

The script downloads the program for your system from this repository's release into `~/.aaos-relay`, checks its
SHA-256 against the value written in the script, and runs it. It needs no sudo and writes nothing outside that
folder. Delete the folder to remove it.

## How it works

```mermaid
flowchart LR
    subgraph browser["Your browser: ivishell.dev"]
        car["Android Automotive<br/>(Linux kernel in WebAssembly)"]
        net["the car's network"]
        adbd["adbd in the car"]
        car --- net
        car --- adbd
    end

    subgraph computer["Your computer"]
        relay["aaos-relay<br/>127.0.0.1:6002"]
        adbport["127.0.0.1:5555"]
        adb["adb / Android Studio"]
        relay --- adbport
    end

    internet(("Internet"))

    net -- "WebSocket /, Wisp protocol:<br/>TCP and UDP streams" --> relay
    adbd -- "WebSocket /adb" --> relay
    relay -- "your own connection" --> internet
    adb -- "adb connect 127.0.0.1:5555" --> adbport
```

- The page speaks to the relay over a WebSocket on `127.0.0.1:6002`. The relay accepts the page of
  `https://ivishell.dev` only (the `Origin` header), so another web site cannot use it.
- **Internet:** the car's TCP and UDP connections travel inside the WebSocket as
  [Wisp](https://github.com/MercuryWorkshop/wisp-protocol) streams, and the relay opens them for real. It refuses
  connections to your computer itself, to your local network and to other private and special address ranges.
- **adb:** the relay listens on the first free port of 5555, 5557 ... 5585 on `127.0.0.1`. Each adb connection is
  joined to a WebSocket from the page, which carries it to adbd in the car.
- It writes no log and keeps nothing.

## Build it yourself

The build is reproducible: the same source and the same Go give the same bytes. Anyone can check that the programs in a
release are built from this source:

```sh
./build.sh /tmp/relay-out          # needs Go; uses Go 1.26.4 (GOTOOLCHAIN)
cat /tmp/relay-out/SHA256SUMS      # the same lines as in relay.sh, relay.ps1 and the release
```

Tests: `go test -race ./...`

## Licence

MIT, see [LICENSE](LICENSE). The relay is based on the relay of
[wasmdroid](https://github.com/Aditya1404Sal/wasmdroid) by Aditya Salunkhe. The programs carry Go's standard library
(BSD-3-Clause) and [github.com/coder/websocket](https://github.com/coder/websocket) (ISC): see
[LICENSES.md](LICENSES.md), which `aaos-relay -licenses` also prints.

ivishell is not affiliated with Google. Android is a trademark of Google LLC.
