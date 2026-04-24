package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ExecRequest struct {
	Command string `json:"command"`
	Cwd     string `json:"cwd"`
}

type ExecResponse struct {
	Output string `json:"output"`
	Error  string `json:"error"`
	Cwd    string `json:"cwd"`
}

var baseDir string

func main() {
	var err error
	baseDir, err = os.Getwd()
	if err != nil {
		baseDir = "/"
	}

	ensureIcons()

	fs := http.FileServer(http.Dir("static"))
	http.Handle("/", fs)
	http.HandleFunc("/api/exec", handleExec)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	fmt.Printf("Term PWA running at http://localhost:%s\n", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}
}

func handleExec(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ExecRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	cwd := req.Cwd
	if cwd == "" {
		cwd = baseDir
	}
	cwd = filepath.Clean(cwd)
	if !strings.HasPrefix(cwd, baseDir) {
		cwd = baseDir
	}

	output, errStr, newCwd := executeCommand(req.Command, cwd)

	resp := ExecResponse{
		Output: output,
		Error:  errStr,
		Cwd:    newCwd,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func executeCommand(cmdLine, cwd string) (string, string, string) {
	parts := parseCommand(cmdLine)
	if len(parts) == 0 {
		return "", "", cwd
	}

	cmd := parts[0]
	args := parts[1:]

	switch cmd {
	case "help":
		return helpText(), "", cwd
	case "echo":
		return strings.Join(args, " "), "", cwd
	case "clear":
		return "__CLEAR__", "", cwd
	case "pwd":
		return cwd, "", cwd
	case "cd":
		if len(args) == 0 {
			return "", "cd: missing argument", cwd
		}
		target := resolvePath(cwd, args[0])
		info, err := os.Stat(target)
		if err != nil || !info.IsDir() {
			return "", "cd: no such directory: " + args[0], cwd
		}
		if !strings.HasPrefix(target, baseDir) {
			return "", "cd: access denied", cwd
		}
		return "", "", target
	case "ls":
		return cmdLs(cwd, args)
	case "cat":
		if len(args) == 0 {
			return "", "cat: missing file argument", cwd
		}
		target := resolvePath(cwd, args[0])
		if !strings.HasPrefix(target, baseDir) {
			return "", "cat: access denied", cwd
		}
		data, err := os.ReadFile(target)
		if err != nil {
			return "", "cat: " + err.Error(), cwd
		}
		return string(data), "", cwd
	case "head":
		return cmdHead(cwd, args)
	case "mkdir":
		if len(args) == 0 {
			return "", "mkdir: missing argument", cwd
		}
		target := resolvePath(cwd, args[0])
		if !strings.HasPrefix(target, baseDir) {
			return "", "mkdir: access denied", cwd
		}
		if err := os.MkdirAll(target, 0755); err != nil {
			return "", "mkdir: " + err.Error(), cwd
		}
		return "", "", cwd
	case "rm":
		if len(args) == 0 {
			return "", "rm: missing argument", cwd
		}
		target := resolvePath(cwd, args[0])
		if !strings.HasPrefix(target, baseDir) {
			return "", "rm: access denied", cwd
		}
		info, err := os.Stat(target)
		if err != nil {
			return "", "rm: " + err.Error(), cwd
		}
		if info.IsDir() {
			return "", "rm: is a directory (use rmdir)", cwd
		}
		if err := os.Remove(target); err != nil {
			return "", "rm: " + err.Error(), cwd
		}
		return "", "", cwd
	case "rmdir":
		if len(args) == 0 {
			return "", "rmdir: missing argument", cwd
		}
		target := resolvePath(cwd, args[0])
		if !strings.HasPrefix(target, baseDir) {
			return "", "rmdir: access denied", cwd
		}
		if err := os.Remove(target); err != nil {
			return "", "rmdir: " + err.Error(), cwd
		}
		return "", "", cwd
	case "touch":
		if len(args) == 0 {
			return "", "touch: missing argument", cwd
		}
		target := resolvePath(cwd, args[0])
		if !strings.HasPrefix(target, baseDir) {
			return "", "touch: access denied", cwd
		}
		f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			return "", "touch: " + err.Error(), cwd
		}
		f.Close()
		return "", "", cwd
	case "write":
		if len(args) < 2 {
			return "", "write: usage: write <file> <content>", cwd
		}
		target := resolvePath(cwd, args[0])
		if !strings.HasPrefix(target, baseDir) {
			return "", "write: access denied", cwd
		}
		content := strings.Join(args[1:], " ") + "\n"
		if err := os.WriteFile(target, []byte(content), 0644); err != nil {
			return "", "write: " + err.Error(), cwd
		}
		return "", "", cwd
	case "date":
		return time.Now().Format(time.RFC3339), "", cwd
	case "whoami":
		u, _ := user.Current()
		if u != nil {
			return u.Username, "", cwd
		}
		return "unknown", "", cwd
	case "uname":
		return runtime.GOOS + " " + runtime.GOARCH, "", cwd
	case "neofetch":
		return neofetch(), "", cwd
	case "exit":
		return "__EXIT__", "", cwd
	default:
		return "", cmd + ": command not found", cwd
	}
}

func parseCommand(cmdLine string) []string {
	var parts []string
	var current strings.Builder
	inQuote := false
	quoteChar := rune(0)

	for _, r := range cmdLine {
		switch {
		case r == ' ' && !inQuote:
			if current.Len() > 0 {
				parts = append(parts, current.String())
				current.Reset()
			}
		case (r == '\'' || r == '"') && !inQuote:
			inQuote = true
			quoteChar = r
		case r == quoteChar && inQuote:
			inQuote = false
			quoteChar = 0
		default:
			current.WriteRune(r)
		}
	}
	if current.Len() > 0 {
		parts = append(parts, current.String())
	}
	return parts
}

func resolvePath(cwd, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(cwd, p))
}

func cmdLs(cwd string, args []string) (string, string, string) {
	target := cwd
	showHidden := false
	longFormat := false

	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			for _, c := range arg[1:] {
				switch c {
				case 'a':
					showHidden = true
				case 'l':
					longFormat = true
				}
			}
		} else {
			target = resolvePath(cwd, arg)
		}
	}

	if !strings.HasPrefix(target, baseDir) {
		return "", "ls: access denied", cwd
	}

	entries, err := os.ReadDir(target)
	if err != nil {
		return "", "ls: " + err.Error(), cwd
	}

	var lines []string
	for _, e := range entries {
		name := e.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		if longFormat {
			info, _ := e.Info()
			mode := info.Mode().String()
			size := strconv.FormatInt(info.Size(), 10)
			mtime := info.ModTime().Format("Jan 02 15:04")
			lines = append(lines, fmt.Sprintf("%s %8s %s %s", mode, size, mtime, name))
		} else {
			if e.IsDir() {
				name += "/"
			}
			lines = append(lines, name)
		}
	}

	if !longFormat {
		sort.Strings(lines)
	}

	return strings.Join(lines, "\n"), "", cwd
}

func cmdHead(cwd string, args []string) (string, string, string) {
	lines := 10
	var fileArg string

	for i, arg := range args {
		if arg == "-n" && i+1 < len(args) {
			lines, _ = strconv.Atoi(args[i+1])
		} else if !strings.HasPrefix(arg, "-") && fileArg == "" {
			fileArg = arg
		}
	}

	if fileArg == "" {
		return "", "head: missing file argument", cwd
	}

	target := resolvePath(cwd, fileArg)
	if !strings.HasPrefix(target, baseDir) {
		return "", "head: access denied", cwd
	}

	data, err := os.ReadFile(target)
	if err != nil {
		return "", "head: " + err.Error(), cwd
	}

	allLines := strings.Split(string(data), "\n")
	if len(allLines) > lines {
		allLines = allLines[:lines]
	}
	return strings.Join(allLines, "\n"), "", cwd
}

func neofetch() string {
	host, _ := os.Hostname()
	u, _ := user.Current()
	username := "unknown"
	if u != nil {
		username = u.Username
	}

	var b strings.Builder
	fmt.Fprintf(&b, "OS:       %s %s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "Host:     %s\n", host)
	fmt.Fprintf(&b, "User:     %s\n", username)
	fmt.Fprintf(&b, "Shell:    term (Go stdlib)\n")
	fmt.Fprintf(&b, "Term:     Monaco Editor\n")
	fmt.Fprintf(&b, "Uptime:   %s\n", time.Since(time.Now().Add(-time.Hour)).String())
	return b.String()
}

func helpText() string {
	return `Available commands:
  help              Show this help message
  echo <text>       Print text
  clear             Clear the terminal
  pwd               Print working directory
  cd <dir>          Change directory
  ls [-la] [dir]    List directory contents
  cat <file>        Display file contents
  head [-n N] <f>   Display first N lines of file
  mkdir <dir>       Create directory
  rmdir <dir>       Remove empty directory
  rm <file>         Remove file
  touch <file>      Create empty file
  write <f> <text>  Write text to file
  date              Show current date
  whoami            Show current user
  uname             Show system info
  neofetch          Show system info (fancy)
  exit              Exit terminal`
}

func ensureIcons() {
	iconDir := filepath.Join("static", "icons")
	os.MkdirAll(iconDir, 0755)

	sizes := []int{192, 512}
	for _, s := range sizes {
		path := filepath.Join(iconDir, fmt.Sprintf("icon-%d.png", s))
		if _, err := os.Stat(path); err == nil {
			continue
		}
		generateIcon(path, s)
	}
}

func generateIcon(path string, size int) {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	bg := color.RGBA{30, 30, 30, 255}
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)

	borderColor := color.RGBA{86, 156, 214, 255}
	border := size / 12

	for x := border; x < size-border; x++ {
		for y := border; y < size-border; y++ {
			if x < border+size/64 || x >= size-border-size/64 ||
				y < border+size/64 || y >= size-border-size/64 {
				img.Set(x, y, borderColor)
			}
		}
	}

	f, err := os.Create(path)
	if err != nil {
		return
	}
	defer f.Close()
	png.Encode(f, img)
}
