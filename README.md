# Term — Browser Terminal Emulator

A Progressive Web App terminal emulator built with Go (stdlib only) and Monaco Editor. Styled with the **dev-terminal** design aesthetic.

## Features

- **Monaco Editor** as the terminal display surface — syntax highlighting, selection, familiar editing feel
- **Real command execution** via Go backend — sandboxed to the project directory
- **PWA** — installable, works offline (app shell cached; Monaco loaded from CDN)
- **Dev-terminal design** — dark editor aesthetic extracted from the [designs](https://github.com/shaoyanji/designs) inventory

## Commands

```
help        Show available commands
echo        Print text
clear       Clear the terminal
pwd         Print working directory
cd          Change directory
ls [-la]    List directory contents
cat         Display file contents
head [-n]   Display first N lines
mkdir       Create directory
rmdir       Remove empty directory
rm          Remove file
touch       Create empty file
write       Write text to file
date        Show current date
whoami      Show current user
uname       Show system info
neofetch    Fancy system info
exit        Exit terminal
```

## Run

```bash
cd /var/lib/hermes/workspace/share/projects/term
go run main.go
```

Open http://localhost:8080

## Build

```bash
go build -o term main.go
./term
```

## Design

- Background: `#1e1e1e`
- Editor chrome: `#252526`
- Borders: `#3e3e42`
- Text: `#d4d4d4`
- Keywords: `#569cd6`
- Strings: `#ce9178`
- Status bar: `#007acc`
- Font: JetBrains Mono

## Stack

- Go 1.21+ (stdlib only)
- Monaco Editor (CDN)
- Vanilla JS
- Pure CSS

## PWA

- `manifest.json` for installability
- `sw.js` caches app shell for offline use
- Icons auto-generated on first run
