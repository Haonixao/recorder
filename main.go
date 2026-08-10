package main

import (
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

var (
	HTTPPort         string = "49542"
	EndFileDir       string
	wsroot           string = "workspace/"
	rootDir          string = ""
	SpeakerInputName string = ""
	DefaultVideoType string = "mkv"
)

func main() {
	println("--------------------------------------")
	println("             Recorder             ")
	println("--------------------------------------")

	HomeDir, HomeDirErr := os.UserHomeDir()
	if HomeDirErr == nil {
		HomeVideo := path.Join(HomeDir, "Videos/Recorder") + "/"
		if os.MkdirAll(HomeVideo, os.ModePerm) == nil {
			wsroot = HomeVideo
		}
	}
	EndFileDir = wsroot

	RunArgs(os.Args)

	if !strings.HasSuffix(wsroot, "/") {
		wsroot = wsroot + "/"
	}
	if !strings.HasSuffix(EndFileDir, "/") {
		EndFileDir = EndFileDir + "/"
	}

	if !MakeDir(wsroot) || !MakeDir(EndFileDir) {
		println("Error: Could not create or access workspace/output directories")
		return
	}

	println("Workspace " + wsroot)
	println("Output dir " + EndFileDir)

	if FileExists("index.html") {
		cwd, cwderr := filepath.Abs("")
		if cwderr == nil {
			rootDir = cwd + "/"
		} else {
			rootDir = "/"
		}
	} else {
		ex, err := os.Executable()
		if err == nil {
			resolvedPath, resolvedErr := filepath.EvalSymlinks(ex)
			if resolvedErr == nil {
				rootDir = filepath.Dir(resolvedPath) + "/"
			} else {
				rootDir = ex + "/"
			}
		}
	}

	println("Operating on " + rootDir)
	if PrintError(InitExec([]string{"ffmpeg", "ffprobe", "echo", "sh", "pactl", "parec"})) {
		return
	}

	// Always try to detect sound input at startup
	DetectSoundInput()

	FullMux := http.NewServeMux()
	FullMux.HandleFunc("/", ServeFull)

	println("Visit http://localhost:" + HTTPPort + " for host interface")

	if err := http.ListenAndServe(":"+HTTPPort, FullMux); err != nil {
		log.Fatal(err)
	}
}

func RunArgs(args []string) {
	SkipNext := false
	for i := 0; i < len(args); i++ {
		if SkipNext {
			SkipNext = false
			continue
		}
		switch args[i] {
		case "-h", "--help":
			PrintHelp()
			os.Exit(0)
		case "-ws", "-workspace":
			if i+1 < len(args) {
				wsroot = args[i+1]
				SkipNext = true
			}
		case "-o", "-output-dir":
			if i+1 < len(args) {
				EndFileDir = args[i+1]
				SkipNext = true
			}
		case "-p", "-port":
			if i+1 < len(args) {
				HTTPPort = args[i+1]
				SkipNext = true
			}
		}
	}
}

func PrintHelp() {
	println(`
Usage : 
	-h, --help: Prints this help
	-ws, -workspace: Sets the workspace folder. Default is '$HOME/Videos/Recorder'
	-o, -output-dir: Sets the output folder. Default is '$HOME/Videos/Recorder'
	-p, -port: Sets the port for the web server. Default is '49542'
`)
}
