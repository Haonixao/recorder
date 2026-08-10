package main

import (
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type (
	API_POST_Recieved func(string, []byte) Response
	API_GET_Recieved  func(string) Response
)

type Response struct {
	body    []byte
	headers map[string]string
}

func BodyResponse(body []byte) Response {
	return Response{body, map[string]string{}}
}

var AudioTasks map[string]chan bool = map[string]chan bool{}

func RecChunkRecieved(path string, chunk []byte) Response {
	paths := strings.Split(path, "/")
	if len(paths) < 3 {
		PrintError(errors.New("RecChunkRecieved: Path is not valid : " + path))
		return BodyResponse([]byte("Error: Path not valid"))
	}

	// ChunkName is something like S-1786307521254_chunk_1
	ChunkName := paths[1]
	ChunkType := paths[2] // webm

	SavedChunkName := ChunkName + "." + ChunkType

	// Simply write the raw bytes to a file. No processing in runtime.
	println("Received chunk: " + SavedChunkName)
	WriteFile(wsroot+SavedChunkName, chunk)

	return BodyResponse([]byte("Host saved " + SavedChunkName))
}

func FinalRecieved(para_paths string, body []byte) Response {
	paths := strings.Split(para_paths, "/")
	if len(paths) < 2 {
		PrintError(errors.New("FinalRecieved: Path is not valid : " + para_paths))
		return BodyResponse([]byte("Host : FinalRecieved : Paths are not valid : " + para_paths))
	}

	path := paths[0]
	newpath := paths[1]

	var gear string = "c"
	var trimStart float64 = 0
	var trimEnd float64 = 0

	if len(paths) >= 5 {
		gear = paths[3]
		trimStart, _ = strconv.ParseFloat(paths[4], 64)
		if len(paths) >= 6 {
			trimEnd, _ = strconv.ParseFloat(paths[5], 64)
		}
	}

	go func() {
		if newpath == "end" {
			println("-----|-|-|------ \n\n\tEnding " + path)
		} else {
			println("Finalizing " + path)
		}

		EndTask, found := AudioTasks[path]
		if found {
			EndTask <- false
			delete(AudioTasks, path)
		}
		if newpath == "end" {
			ExcecCmdToString("pkill parec")
		}

		Sbody := string(body)
		Sbody = strings.ReplaceAll(Sbody, "\r", "")
		matches := strings.Split(Sbody, "\n")

		ChunkList := make([]string, 0, len(matches))

		for _, match := range matches {
			match = strings.TrimSpace(match)
			if len(match) > 0 {
				fl := match + ".webm"
				chnk := wsroot + fl

				if FileExists(chnk) {
					ChunkList = append(ChunkList, fl)
				} else {
					println("FinalRecieved: Skipping missing chunk " + fl)
				}
			}
		}

		if len(ChunkList) == 0 {
			println("FinalRecieved: No chunks found to merge for " + path)
			return
		}

		APath := path + ".wav"
		AudioFound := false
		if FileExists(wsroot + APath) {
			AudioFound = true
		} else {
			time.Sleep(500 * time.Millisecond)
			if FileExists(wsroot + APath) {
				AudioFound = true
			}
		}

		var FinalVideoPath string = path + "-video." + DefaultVideoType

		compressionArgs := []string{"-c:v", "copy"}
		colorFlags := []string{"-pix_fmt", "yuv420p", "-color_range", "pc", "-colorspace", "bt709", "-color_trc", "bt709", "-color_primaries", "bt709"}

		switch gear {
		case "low":
			compressionArgs = append([]string{"-c:v", "libx264", "-crf", "18", "-preset", "slow"}, colorFlags...)
		case "mid":
			compressionArgs = append([]string{"-c:v", "libx264", "-crf", "24", "-preset", "medium"}, colorFlags...)
		case "high":
			compressionArgs = append([]string{"-c:v", "libx264", "-crf", "30", "-preset", "faster"}, colorFlags...)
		}

		fflist := ""
		for _, chfile := range ChunkList {
			fflist += "file '" + chfile + "'\n"
		}
		fflistPath := path + ".fflist"
		WriteFile(wsroot+fflistPath, []byte(fflist))

		args := []string{"-y", "-f", "concat", "-safe", "0", "-i", fflistPath}
		args = append(args, compressionArgs...)
		args = append(args, FinalVideoPath)

		HiOut, HiErr := ExcecProgramToString("ffmpeg", args...)
		println("\n\n" + HiOut + "\n\n")

		var EndFile string
		if newpath == "end" && len(paths) >= 3 {
			EndFile = EndFileDir + paths[2] + "." + DefaultVideoType
		} else {
			EndFile = EndFileDir + path + "." + DefaultVideoType
		}

		var finalArgs []string
		if AudioFound {
			finalArgs = []string{"-y", "-i", FinalVideoPath, "-i", APath, "-map", "0:v", "-map", "1:a", "-c:v", "copy", "-c:a", "aac", "-b:a", "192k", "-shortest"}
		} else {
			finalArgs = []string{"-y", "-i", FinalVideoPath, "-c", "copy"}
		}

		if trimStart > 0 || trimEnd > 0 {
			duration, err := GetVideoDuration(FinalVideoPath)
			if err == nil {
				if trimStart > 0 {
					finalArgs = append(finalArgs, "-ss", strconv.FormatFloat(trimStart, 'f', -1, 64))
				}
				if trimEnd > 0 && duration > trimEnd {
					finalArgs = append(finalArgs, "-to", strconv.FormatFloat(duration-trimEnd, 'f', -1, 64))
				}
			}
		}

		finalArgs = append(finalArgs, EndFile)
		MuxOut, MuxErr := ExcecProgramToString("ffmpeg", finalArgs...)
		println(MuxOut)
		PrintError(MuxErr)

		if AudioFound {
			DeleteFiles(wsroot + APath)
		}
		DeleteFiles(wsroot + FinalVideoPath)
		for _, chnk := range ChunkList {
			DeleteFiles(wsroot + chnk)
		}
		DeleteFiles(wsroot + fflistPath)

		if !PrintError(HiErr) && !PrintError(MuxErr) {
			println("Successfully created " + EndFile)
		}
	}()

	return BodyResponse([]byte("Finalizing started for " + path))
}

func EndRecieved(path string, body []byte) Response {
	go func() {
		println("Ended " + path)
	}()

	return BodyResponse([]byte("End Recieved " + path))
}

func Handshake(path string) Response {
	go ExcecProgram("echo", "Host Ready")
	return BodyResponse([]byte("Host Ready"))
}

func OpenOutputDirAPI(path string) Response {
	go OpenProgram("xdg-open", EndFileDir)
	return BodyResponse([]byte("Opening " + EndFileDir))
}

func CompressExistingAPI(para_path string) Response {
	parts := strings.Split(para_path, "/")
	if len(parts) < 2 {
		return BodyResponse([]byte("Invalid parameters"))
	}

	filename := parts[0]
	gear := parts[1]
	var trimStart float64 = 0
	var trimEnd float64 = 0

	if len(parts) >= 3 {
		trimStart, _ = strconv.ParseFloat(parts[2], 64)
		if len(parts) >= 4 {
			trimEnd, _ = strconv.ParseFloat(parts[3], 64)
		}
	}

	inputPath := EndFileDir + filename + ".mkv"

	if !FileExists(inputPath) {
		return Response{
			body:    []byte("File not found"),
			headers: map[string]string{"status": "404"},
		}
	}

	suffix := "_" + gear
	if gear == "c" {
		suffix = "_raw"
	} else {
		suffix += "_compress"
	}

	if trimStart > 0 || trimEnd > 0 {
		suffix += "_trimmed"
	}
	outputPath := EndFileDir + filename + suffix + ".mkv"

	colorFlags := []string{"-pix_fmt", "yuv420p", "-color_range", "pc", "-colorspace", "bt709", "-color_trc", "bt709", "-color_primaries", "bt709"}
	var compressionArgs []string

	switch gear {
	case "low":
		compressionArgs = append([]string{"-c:v", "libx264", "-crf", "18", "-preset", "slow"}, colorFlags...)
	case "mid":
		compressionArgs = append([]string{"-c:v", "libx264", "-crf", "24", "-preset", "medium"}, colorFlags...)
	case "high":
		compressionArgs = append([]string{"-c:v", "libx264", "-crf", "30", "-preset", "faster"}, colorFlags...)
	case "c":
		compressionArgs = []string{"-c:v", "copy"}
	default:
		return BodyResponse([]byte("Invalid compression mode"))
	}

	go func() {
		println("Background processing started: " + filename + " -> " + gear)
		args := []string{"-y", "-i", inputPath}

		if trimStart > 0 || trimEnd > 0 {
			duration, err := GetVideoDuration(inputPath)
			if err == nil {
				if trimStart > 0 {
					args = append(args, "-ss", strconv.FormatFloat(trimStart, 'f', -1, 64))
				}
				if trimEnd > 0 && duration > trimEnd {
					args = append(args, "-to", strconv.FormatFloat(duration-trimEnd, 'f', -1, 64))
				}
			}
		}

		args = append(args, compressionArgs...)
		args = append(args, "-c:a", "copy", outputPath)

		HiOut, HiErr := ExcecProgramToString("ffmpeg", args...)
		println(HiOut)
		if !PrintError(HiErr) {
			println("Successfully compressed " + filename + " to " + outputPath)
		}
	}()

	return BodyResponse([]byte("Processing started. Output will be: " + filename + suffix + ".mkv"))
}

func GetVideoDuration(filePath string) (float64, error) {
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", filePath).Output()
	if err != nil {
		return 0, err
	}
	s := strings.TrimSpace(string(out))
	return strconv.ParseFloat(s, 64)
}

func DetectSoundInput() {
	// Try pactl first (modern), then pacmd (legacy)
	DSo, DSErr := ExcecProgramToString("pactl", "list", "short", "sinks")
	if DSErr != nil {
		DSo, DSErr = ExcecProgramToString("pacmd", "list-sinks")
	}

	if DSErr != nil {
		println("Error detecting sound devices: " + DSErr.Error())
		return
	}

	// Pattern for pactl short output: "ID NAME MODULE FORMAT..."
	// Pattern for pacmd output: "name: <...>"
	rePactl := regexp.MustCompile(`\d+\s+([^\s]+)`)
	rePacmd := regexp.MustCompile(`name: <(.*)>`)

	var matches [][]string
	if strings.Contains(DSo, "name: <") {
		matches = rePacmd.FindAllStringSubmatch(DSo, -1)
	} else {
		matches = rePactl.FindAllStringSubmatch(DSo, -1)
	}

	if len(matches) <= 0 {
		println("No sound device found")
		return
	}

	SoundInputs := map[string]string{}
	for i, match := range matches {
		if len(match) == 2 {
			name := match[1]
			// We need the monitor of the sink to record output
			monitorName := name
			if !strings.HasSuffix(name, ".monitor") {
				monitorName = name + ".monitor"
			}
			println("Sound device detected: " + monitorName)
			SoundInputs[strconv.Itoa(i)] = monitorName
		}
	}

	if len(SoundInputs) == 0 {
		return
	} else if len(SoundInputs) == 1 {
		SpeakerInputName = SoundInputs["0"]
	} else {
		// If multiple, just pick the first one for now
		SpeakerInputName = SoundInputs["0"]
		for _, name := range SoundInputs {
			if strings.Contains(name, "analog-stereo") {
				SpeakerInputName = name
				break
			}
		}
	}
	println("Selected system sound device: " + SpeakerInputName)
}

func StartRec(path string) Response {
	// path will be sessionID/audioSource
	parts := strings.Split(path, "/")
	sessionID := parts[0]
	audioSource := "none"
	if len(parts) > 1 {
		audioSource = parts[1]
	}

	if audioSource == "system" {
		if SpeakerInputName == "" {
			DetectSoundInput()
		}

		if SpeakerInputName != "" {
			println("Starting system audio recording for " + sessionID)
			go startRecSysAudio(sessionID)
			return BodyResponse([]byte("Started with system audio"))
		}
	}

	return BodyResponse([]byte("Started without system audio"))
}

func startRecSysAudio(filename string) {
	EndTask := make(chan bool)

	ExcecCmdToString("pkill parec")
	ExcecCmdTask("parec -d "+SpeakerInputName+".monitor --file-format=wav "+filename+".wav", EndTask)

	AudioTasks[filename] = EndTask
}
