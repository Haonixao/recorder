'use strict';

var mediaRecorder;
var mediaStream;

var RecordEnabled = false;
var chunkLength = 5000; // 5 seconds
var sessionID = "";
var fileindex = 1;
var isFinalizing = false;

var QualityOptions;
var GUMConstraints;
var Host_Encoding = "c";
var BestVideoFormat = "webm";

function Init_main() {
  // Force unregister all service workers to prevent caching issues
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.getRegistrations().then(function (registrations) {
      for (let registration of registrations) {
        registration.unregister();
        console.log("ServiceWorker unregistered");
      }
    });
  }

  const supportedMimeTypes = getSupportedMimeTypes();
  let best = supportedMimeTypes[0];
  BestVideoFormat = best.vtype;

  document.getElementById("LblEnc").innerHTML = "Your browser will encode in " + best.mime + " format";

  // Set initial filename with timestamp
  document.getElementById("TxtFileName").value = "Record-" + Date.now();
  document.getElementById("TxtFileExt").innerHTML = ".mkv";

  UpdateQualitySettings();
  GetURL("handshake/init");

  const DivSetQlt = document.getElementById('DivSetQlt');
  const DivControls = document.getElementById('DivControls');

  if (navigator.mediaDevices && 'getDisplayMedia' in navigator.mediaDevices) {
    DivSetQlt.hidden = false;
    DivControls.hidden = false;
  } else {
    alert('getDisplayMedia is not supported');
  }
}

Init_main();

function StartRec() {
  if (RecordEnabled) return;

  navigator.mediaDevices.getDisplayMedia(GUMConstraints)
    .then(handleSuccess, handleError);
}

function handleSuccess(stream) {
  mediaStream = stream;
  RecordEnabled = true;
  isFinalizing = false;
  fileindex = 1;

  // Session ID is used for internal chunk naming
  sessionID = "S-" + Date.now();

  document.getElementById('startRecButton').disabled = true;
  document.getElementById('stopRecButton').disabled = false;

  // Handle user stopping sharing via browser UI
  stream.getVideoTracks()[0].addEventListener('ended', () => {
    if (RecordEnabled) {
      StopRec();
    }
  });

  const audioSource = document.getElementById("SlctAudio").value;
  GetURL("start/" + sessionID + "/" + audioSource);

  startRecordingChunks();
}

function startRecordingChunks() {
  if (!RecordEnabled) return;

  mediaRecorder = new MediaRecorder(mediaStream, QualityOptions);
  mediaRecorder.ondataavailable = (event) => {
    if (event.data.size > 0) {
      uploadChunk(event.data, fileindex++);
    }
  };

  mediaRecorder.start();

  // Restart recorder every 5 seconds to send chunks
  setTimeout(() => {
    if (RecordEnabled) {
      mediaRecorder.stop();
      startRecordingChunks();
    }
  }, chunkLength);
}

function uploadChunk(blob, index) {
  const chunkName = sessionID + "_chunk_" + index;
  const path = `recchunk/${Host_Encoding}/${chunkName}/${BestVideoFormat}`;

  fetch(`/api/` + path, { method: "POST", body: blob })
    .then(r => console.log("Chunk uploaded:", chunkName));
}

function StopRec() {
  if (!RecordEnabled) return;
  RecordEnabled = false;

  if (mediaRecorder && mediaRecorder.state !== "inactive") {
    mediaRecorder.stop();
  }

  if (mediaStream) {
    mediaStream.getTracks().forEach(track => track.stop());
  }

  setTimeout(FinalizeRecord, 1000);
}

function FinalizeRecord() {
  if (isFinalizing) return;
  isFinalizing = true;

  let userFilename = document.getElementById("TxtFileName").value.trim();
  if (userFilename === "") userFilename = sessionID;

  // Remove spaces and encode for URL
  userFilename = encodeURIComponent(userFilename.replace(/\s+/g, '-'));

  let fflist = "";
  for (let i = 1; i < fileindex; i++) {
    fflist += sessionID + "_chunk_" + i + "\n";
  }

  const trimStart = parseFloat(document.getElementById("InpTrimStart").value) || 0;
  const trimEnd = parseFloat(document.getElementById("InpTrimEnd").value) || 0;

  // Pass Host_Encoding (compression mode) and trim settings to the server
  const path = `final/${sessionID}/end/${userFilename}/${Host_Encoding}/${trimStart}/${trimEnd}`;

  fetch(`/api/` + path, { method: "POST", body: new Blob([fflist], { type: 'text/plain' }) })
    .then(r => r.text())
    .then(msg => {
      console.log("Finalized:", msg);
      alert("Recording saved as " + decodeURIComponent(userFilename) + ".mkv");
      resetUI();
    })
    .catch(err => {
      console.error("Finalization failed:", err);
      isFinalizing = false;
    });
}

function resetUI() {
  document.getElementById('startRecButton').disabled = false;
  document.getElementById('stopRecButton').disabled = true;
  document.getElementById("TxtFileName").value = "Record-" + Date.now();
  isFinalizing = false;
  RecordEnabled = false;
}

function OpenOutputDir() {
  GetURL("openoutput");
}

function CompressExisting() {
  const filename = document.getElementById("TxtFileName").value.trim();
  if (filename === "") {
    alert("Please enter a filename to compress");
    return;
  }

  const gear = document.getElementById("SlctEnc").value;
  const trimStart = parseFloat(document.getElementById("InpTrimStart").value) || 0;
  const trimEnd = parseFloat(document.getElementById("InpTrimEnd").value) || 0;

  const path = `compress/${encodeURIComponent(filename)}/${gear}/${trimStart}/${trimEnd}`;

  fetch(`/api/` + path)
    .then(r => {
      if (r.status === 404) {
        alert("File not found: " + filename + ".mkv");
        throw new Error("404");
      }
      return r.text();
    })
    .then(msg => {
      alert(msg);
    })
    .catch(err => {
      if (err.message !== "404") {
        console.error("Compression failed:", err);
      }
    });
}

function handleError(error) {
  console.error(`Error: ${error.name}`, error);
  alert(`Error: ${error.name}`);
}

async function GetURL(path) {
  fetch(`/api/` + path).then(r => r.text()).then(v => console.log("API GET:", path, v));
}

function UpdateQualitySettings() {
  const fps = parseInt(document.getElementById("InpFPS").value);
  const mbps = parseFloat(document.getElementById("InpMbps").value);
  const audioSource = document.getElementById("SlctAudio").value;

  GUMConstraints = { video: true, audio: false };
  if (audioSource === "browser") {
    GUMConstraints.audio = true;
  }

  QualityOptions = { mimeType: `video/${BestVideoFormat}` };

  let statusText = "Auto quality";

  if (!isNaN(fps) && fps > 0) {
    GUMConstraints.video = {
      frameRate: { ideal: fps, max: fps }
    };
    statusText = `${fps} FPS`;
  }

  if (!isNaN(mbps) && mbps > 0) {
    QualityOptions.videoBitsPerSecond = Math.floor(mbps * 1000000);
    if (statusText === "Auto quality") {
      statusText = `${mbps} Mbps`;
    } else {
      statusText += ` @ ${mbps} Mbps`;
    }
  }

  document.getElementById("LblQlty").innerHTML = statusText;
}

function SelectEncChanged() {
  Host_Encoding = document.getElementById("SlctEnc").value;
}

function getSupportedMimeTypes() {
  const VIDEO_TYPES = ["webm", "mp4"];
  const VIDEO_CODECS = ["h264", "vp9", "vp8"];
  const supported = [];
  VIDEO_TYPES.forEach(type => {
    VIDEO_CODECS.forEach(codec => {
      const mime = `video/${type};codecs=${codec}`;
      if (MediaRecorder.isTypeSupported(mime)) supported.push({ mime, vtype: type });
    });
    if (MediaRecorder.isTypeSupported(`video/${type}`)) supported.push({ mime: `video/${type}`, vtype: type });
  });
  return supported;
}
