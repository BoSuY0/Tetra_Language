package wasm32_web_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	compiler "tetra_language/compiler"
	wasm32web "tetra_language/compiler/codegen/backend/wasm32_web"
)

func TestBrowserSurfaceHostV2RendersCanonicalPixelsOnRealWebGPUAdapter(t *testing.T) {
	if os.Getenv("TETRA_REAL_WEBGPU_E2E") != "1" {
		t.Skip("set TETRA_REAL_WEBGPU_E2E=1 to require a usable real Chromium WebGPU adapter")
	}
	chromium, err := exec.LookPath("chromium")
	if err != nil {
		t.Fatal("chromium not found for required real WebGPU E2E")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("node not found for required real WebGPU E2E")
	}

	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "loader.mjs"), wasm32web.LoaderModule("app.wasm"), 0o600); err != nil {
		t.Fatal(err)
	}
	page := `<!doctype html><html><head><style>html,body{margin:0;background:#000;overflow:hidden}#result{display:none}canvas{position:absolute;left:0;top:0;width:4px;height:4px}</style></head><body><pre id="result">started</pre><canvas id="surface"></canvas><script type="module">
import { createSurfaceHostV2BrowserBridge } from "./loader.mjs";
const result = document.querySelector("#result"), canvas = document.querySelector("#surface");
const memory = new WebAssembly.Memory({ initial: 2 });
const instanceRef = { instance: { exports: { memory } } };
	const view = new DataView(memory.buffer), states = [];
	let stage = "startup", realDevice = null, lastTexture = null, configuredUsage = 0;
	if (!navigator.gpu || !globalThis.GPUDevice) throw new Error("navigator.gpu/GPUDevice unavailable");
	let configuredFormat = navigator.gpu.getPreferredCanvasFormat();
	const nativeCreateShaderModule = GPUDevice.prototype.createShaderModule;
	Object.defineProperty(GPUDevice.prototype, "createShaderModule", { configurable: true, value: function(descriptor) {
		realDevice=this;
		return nativeCreateShaderModule.call(this,descriptor);
	}});
	const nativeGetContext = HTMLCanvasElement.prototype.getContext;
	HTMLCanvasElement.prototype.getContext = function(kind, ...args) {
		const context=nativeGetContext.call(this,kind,...args);
		if (kind !== "webgpu" || !context) return context;
		return {
			configure(configuration) { configuredFormat=configuration.format; configuredUsage=Number(configuration.usage || 0); return context.configure(configuration); },
			getCurrentTexture() { lastTexture=context.getCurrentTexture(); return lastTexture; },
		};
	};
const host = createSurfaceHostV2BrowserBridge(instanceRef, {
  canvas, synchronousPresent: true, enableWebGPU: true,
  frameLease: { ptr: 8192, capacity: 64, stride: 16 },
  gpuStateSink(state) { states.push({ state: String(state.state || ""), diagnostic: String(state.diagnostic || "") }); },
});
const spec = 0, out = 64, lease = 80, packet = 1024, generation = 29;
for (const [index, value] of [2, 4*64, 4*64, 64, 0, 0, 0, 0].entries()) view.setInt32(spec+index*4, value, true);
if (host.__tetra_surface_host_v2_window_create(spec, 8, out) !== 0) throw new Error("window create");
const handle = view.getInt32(out, true), put = (offset, value) => view.setInt32(packet+offset, value, true);
const align8 = value => (value+7)&~7;
function writePacket() {
  const opacity = [19,13,0,0,0,0,0,0,256,256,0,0,255];
  const save = [1,12,0,0,0,0,0,0,256,256,0,0];
  const clip = [4,16,0,0,0,0,0,0,128,256,0,0,0,0,128,256];
  const fill = [7,20,0,0,0,0,0,0,256,256,0,0,0,0,256,256,255,0,0,255];
  const restore = [2,12,0,0,0,0,0,0,256,256,0,0];
  const pop = [20,12,0,0,0,0,0,0,256,256,0,0];
  const commands = [...opacity, ...save, ...clip, ...fill, ...restore, ...pop];
  const commandWords = 11 + commands.length;
  const displayLength = 24 + (commandWords+2)*4, displayOffset = 256;
  const resourceLength = 40, resourceOffset = align8(displayOffset+displayLength);
  const damageOffset = align8(resourceOffset+resourceLength), metricsOffset = damageOffset+32;
  const packetLength = metricsOffset+48;
  new Uint8Array(memory.buffer, packet, packetLength).fill(0);
  for (const [offset, value] of [[0,843600724],[4,2],[8,256],[12,packetLength],[20,handle],[24,generation],
		[28,256],[32,256],[36,64],[40,generation],[44,5]]) put(offset,value);
  const sections = [[displayOffset,displayLength],[resourceOffset,resourceLength],[damageOffset,32],[metricsOffset,48],[packetLength,0]];
  for (let index=0; index<sections.length; index++) {
    put((13+index*2)*4, sections[index][0]); put((14+index*2)*4, sections[index][1]);
  }
  for (const [offset,value] of [[0,843859028],[4,2],[8,generation],[12,commandWords],[16,2]]) put(displayOffset+offset,value);
  const words = [1145850956,generation,commandWords,6,0,0,0,0,0,0,0,...commands];
  for (let index=0; index<words.length; index++) put(displayOffset+24+index*4, words[index]);
  put(displayOffset+24+commandWords*4,1145850956); put(displayOffset+28+commandWords*4,0);
  for (const [index,value] of [844256084,2,generation,0,11,0,15,0,0,0].entries()) put(resourceOffset+index*4,value);
  for (const [offset,value] of [[0,843924564],[4,2],[8,generation],[12,1],[16,64],[20,0],[24,0],[28,0]]) put(damageOffset+offset,value);
  for (const [index,value] of [844383565,2,generation,1,1000,9000,0,0,0,0,0,0].entries()) put(metricsOffset+index*4,value);
  return packetLength;
}
function present() {
  if (host.__tetra_surface_host_v2_acquire_frame(handle,64,lease,6) !== 0) throw new Error("acquire");
  const status = host.__tetra_surface_host_v2_present_damage(handle,packet,writePacket());
  if (status !== 0) throw new Error("present:"+status);
}
function canonicalReference() {
  const pixels = new Uint8Array(memory.buffer,8192,64);
  pixels.fill(0);
  for (let y=0; y<4; y++) for (let x=0; x<2; x++) {
    const at=(y*4+x)*4; pixels[at]=0; pixels[at+1]=0; pixels[at+2]=255; pixels[at+3]=255;
  }
}
async function readTextureRGBA() {
	if (!realDevice || !lastTexture) throw new Error("real WebGPU device/texture was not captured");
	if (!(configuredUsage & GPUTextureUsage.COPY_SRC)) throw new Error("production swapchain texture is not COPY_SRC auditable");
	const bytesPerRow=256, buffer=realDevice.createBuffer({ size:bytesPerRow*4,
		usage:GPUBufferUsage.COPY_DST | GPUBufferUsage.MAP_READ });
	const encoder=realDevice.createCommandEncoder();
	encoder.copyTextureToBuffer({texture:lastTexture},{buffer,bytesPerRow},{width:4,height:4,depthOrArrayLayers:1});
	realDevice.queue.submit([encoder.finish()]);
	await buffer.mapAsync(GPUMapMode.READ);
	const mapped=new Uint8Array(buffer.getMappedRange()), rgba=new Uint8Array(64);
	for (let y=0; y<4; y++) for (let x=0; x<4; x++) {
		const source=y*bytesPerRow+x*4,target=(y*4+x)*4;
		if (configuredFormat === "bgra8unorm") {
			rgba[target]=mapped[source+2]; rgba[target+1]=mapped[source+1]; rgba[target+2]=mapped[source]; rgba[target+3]=mapped[source+3];
		} else {
			rgba[target]=mapped[source]; rgba[target+1]=mapped[source+1]; rgba[target+2]=mapped[source+2]; rgba[target+3]=mapped[source+3];
		}
	}
	buffer.unmap(); buffer.destroy();
	return rgba;
}
(async()=>{
	stage="cpu-reference";
	canonicalReference();
	present(); present(); present();
	const cpu=Array.from(canvas.getContext("2d").getImageData(0,0,4,4).data);
	stage="probe";
	for (let index=0; index<300 && !states.some(state=>state.state==="ready"); index++) await new Promise(resolve=>setTimeout(resolve,10));
	if (!states.some(state=>state.state==="ready")) throw new Error("real WebGPU device never became ready: "+JSON.stringify(states));
	stage="gpu-present";
	present();
	stage="gpu-texture-readback";
	const gpu=Array.from(await readTextureRGBA());
	const equal=cpu.length===gpu.length && cpu.every((value,index)=>value===gpu[index]);
	result.textContent="exit:0:"+JSON.stringify({ adapter:true, device:states.some(state=>state.state==="ready") && !!realDevice,
		format:configuredFormat, usage:configuredUsage, equal, cpu, gpu, gpu_errors:[], states });
})().catch(error=>{result.textContent="error:"+stage+":"+String(error && error.stack || error);});
</script></body></html>`
	if err := os.WriteFile(filepath.Join(tmp, "index.html"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}

	raw := runRealWebGPUPage(t, chromium, node, tmp)
	const prefix = "exit:0:"
	if !strings.HasPrefix(raw, prefix) {
		t.Fatalf("real WebGPU canonical pixel run failed: %s", raw)
	}
	var evidence struct {
		Adapter     bool              `json:"adapter"`
		Device      bool              `json:"device"`
		AdapterInfo map[string]string `json:"adapter_info"`
		Format      string            `json:"format"`
		Equal       bool              `json:"equal"`
		CPU         []uint8           `json:"cpu"`
		GPU         []uint8           `json:"gpu"`
		GPUErrors   []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
			Line    int    `json:"line"`
			Column  int    `json:"column"`
		} `json:"gpu_errors"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(raw, prefix)), &evidence); err != nil {
		t.Fatalf("decode real WebGPU evidence: %v\n%s", err, raw)
	}
	if !evidence.Adapter || !evidence.Device || evidence.Format == "" {
		t.Fatalf("real WebGPU adapter/device/swapchain was not usable: %#v", evidence)
	}
	if len(evidence.GPUErrors) != 0 {
		t.Fatalf("real WebGPU emitted uncaptured validation errors: %v", evidence.GPUErrors)
	}
	if !evidence.Equal || len(evidence.CPU) != 64 || len(evidence.GPU) != 64 {
		t.Fatalf("canonical CPU/WebGPU pixels differ: format=%s cpu=%v gpu=%v", evidence.Format, evidence.CPU, evidence.GPU)
	}
	t.Logf("real WebGPU adapter=%v format=%s matched %d canonical RGBA bytes", evidence.AdapterInfo, evidence.Format, len(evidence.GPU))
}

func TestBrowserSurfaceHostV2RendersMixedResourceLayerPixelsOnRealWebGPUAdapter(t *testing.T) {
	if os.Getenv("TETRA_REAL_WEBGPU_E2E") != "1" {
		t.Skip("set TETRA_REAL_WEBGPU_E2E=1 to require a usable real Chromium WebGPU adapter")
	}
	chromium, err := exec.LookPath("chromium")
	if err != nil {
		t.Fatal("chromium not found for required real WebGPU E2E")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("node not found for required real WebGPU E2E")
	}

	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "loader.mjs"), wasm32web.LoaderModule("app.wasm"), 0o600); err != nil {
		t.Fatal(err)
	}
	cpuReference := renderMixedResourceLayerCPUReference(t, tmp)
	cpuValues := make([]int, len(cpuReference))
	for index, value := range cpuReference {
		cpuValues[index] = int(value)
	}
	cpuJSON, err := json.Marshal(cpuValues)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "cpu-reference.json"), cpuJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	page := `<!doctype html><html><head><style>html,body{margin:0;background:#000;overflow:hidden}#result{display:none}canvas{position:absolute;left:0;top:0;width:4px;height:4px}</style></head><body><pre id="result">started</pre><canvas id="surface"></canvas><script type="module">
import { createSurfaceHostV2BrowserBridge } from "./loader.mjs";
const result=document.querySelector("#result"),canvas=document.querySelector("#surface");
const memory=new WebAssembly.Memory({initial:2}),instanceRef={instance:{exports:{memory}}};
const view=new DataView(memory.buffer),states=[];
let stage="startup",realDevice=null,lastTexture=null,configuredFormat="",configuredUsage=0;
let deviceRequested=false,releaseDevice=null;
if(!navigator.gpu||!globalThis.GPUAdapter||!globalThis.GPUDevice)throw new Error("navigator.gpu WebGPU globals unavailable");
const nativeRequestDevice=GPUAdapter.prototype.requestDevice;
Object.defineProperty(GPUAdapter.prototype,"requestDevice",{configurable:true,value:function(...args){
  deviceRequested=true;
  const pending=nativeRequestDevice.call(this,...args);
  return new Promise((resolve,reject)=>{releaseDevice=()=>pending.then(resolve,reject);});
}});
const nativeCreateShaderModule=GPUDevice.prototype.createShaderModule;
Object.defineProperty(GPUDevice.prototype,"createShaderModule",{configurable:true,value:function(descriptor){
  realDevice=this;return nativeCreateShaderModule.call(this,descriptor);
}});
const nativeGetContext=HTMLCanvasElement.prototype.getContext;
HTMLCanvasElement.prototype.getContext=function(kind,...args){
  const context=nativeGetContext.call(this,kind,...args);
  if(kind!=="webgpu"||!context)return context;
  return {configure(configuration){configuredFormat=configuration.format;configuredUsage=Number(configuration.usage||0);return context.configure(configuration);},
    getCurrentTexture(){lastTexture=context.getCurrentTexture();return lastTexture;}};
};
const host=createSurfaceHostV2BrowserBridge(instanceRef,{canvas,synchronousPresent:true,enableWebGPU:true,
  frameLease:{ptr:8192,capacity:64,stride:16},
  gpuStateSink(state){states.push({state:String(state.state||""),diagnostic:String(state.diagnostic||"")});}});
const spec=0,out=64,lease=80,packet=1024,generation=31;
for(const [index,value] of [2,4*64,4*64,64,0,0,0,0].entries())view.setInt32(spec+index*4,value,true);
if(host.__tetra_surface_host_v2_window_create(spec,8,out)!==0)throw new Error("window create");
const handle=view.getInt32(out,true),put=(offset,value)=>view.setInt32(packet+offset,value,true),align8=value=>(value+7)&~7;
function writePacket(){
  const opacity=[19,13,0,0,0,0,0,0,256,256,0,0,128];
  const save=[1,12,0,0,0,0,0,0,256,256,0,0];
  const transform=[3,18,0,0,0,0,0,0,256,256,0,0,65536,32768,0,65536,64,0];
  const innerTransform=[3,18,0,0,0,0,0,0,256,256,0,0,65536,0,32768,65536,0,64];
  const clipPath=[6,30,0,0,0,0,0,0,256,256,0,0,0,0,128,128,301,318,335,352,369,386,403,420,-1,2,0,0,128,128];
  const image=[17,30,0,0,0,0,0,0,256,256,0,0,0,0,256,256,3,101,118,135,152,169,186,203,220,2,2,0,16,1];
  const gradient=[13,30,0,0,0,0,0,0,256,256,0,0,2,0,0,256,256,0,0,256,0,-16776961,0,65535,65536,1,64,64,64,64];
  const fillPath=[9,30,0,0,0,0,0,0,128,128,0,0,0,0,128,128,301,318,335,352,369,386,403,420,-1,2,0,0,128,128];
  const strokePath=[12,30,0,0,0,0,0,0,128,128,0,0,0,0,128,128,301,318,335,352,369,386,403,420,-1,64,0,0,128,128];
  const glyph=[16,33,0,0,0,0,0,0,256,256,0,0,0,0,256,256,7,896,-1,0,2,41,0,64,0,0,0,41,1,64,0,0,0];
  const border=[14,25,0,0,0,0,0,0,256,256,0,0,0,0,256,256,64,255,0,0,255,64,64,64,64];
  const shadow=[15,27,0,0,0,0,0,0,256,256,0,0,128,128,64,64,-1,0,0,512,0,2,255,64,64,64,64];
  const restore=[2,12,0,0,0,0,0,0,256,256,0,0];
  const pop=[20,12,0,0,0,0,0,0,256,256,0,0];
  const commands=[...opacity,...save,...transform,...save,...innerTransform,...clipPath,...image,...gradient,...fillPath,...strokePath,...glyph,...border,...shadow,...restore,...restore,...pop];
  const commandWords=11+commands.length,displayLength=24+(commandWords+2)*4,displayOffset=256;
  const resourceLength=312,resourceOffset=align8(displayOffset+displayLength),damageOffset=align8(resourceOffset+resourceLength);
  const metricsOffset=damageOffset+32,packetLength=metricsOffset+48;
  new Uint8Array(memory.buffer,packet,packetLength).fill(0);
  for(const [offset,value] of [[0,843600724],[4,2],[8,256],[12,packetLength],[20,handle],[24,generation],
    [28,256],[32,256],[36,64],[40,generation],[44,5]])put(offset,value);
  const sections=[[displayOffset,displayLength],[resourceOffset,resourceLength],[damageOffset,32],[metricsOffset,48],[packetLength,0]];
  for(let index=0;index<sections.length;index++){put((13+index*2)*4,sections[index][0]);put((14+index*2)*4,sections[index][1]);}
  for(const [offset,value] of [[0,843859028],[4,2],[8,generation],[12,commandWords],[16,2]])put(displayOffset+offset,value);
  const words=[1145850956,generation,commandWords,16,0,0,0,0,0,0,0,...commands];
  for(let index=0;index<words.length;index++)put(displayOffset+24+index*4,words[index]);
  put(displayOffset+24+commandWords*4,1145850956);put(displayOffset+28+commandWords*4,0);
  for(const [index,value] of [844256084,2,generation,1,11,2,15,4,104,0].entries())put(resourceOffset+index*4,value);
  for(const [index,value] of [7,41,896,2,2,2,0,2,0,4,generation].entries())put(resourceOffset+40+index*4,value);
  for(const [index,value] of [101,118,135,152,169,186,203,220,generation,2,2,8,0,16,1].entries())put(resourceOffset+84+index*4,value);
  const pathWords=[826429524,1,0,0,128,128,4,22,1,2,0,0,2,2,128,0,2,2,0,128,6,0];
  for(const [index,value] of [301,318,335,352,369,386,403,420,generation,2,2,0,16,pathWords.length*4,2].entries())put(resourceOffset+144+index*4,value);
  new Uint8Array(memory.buffer,packet+resourceOffset+204,4).set([255,128,64,0]);
  new Uint8Array(memory.buffer,packet+resourceOffset+208,16).set([20,30,40,128,45,55,65,255,75,85,95,255,105,115,125,255]);
  for(const [index,value] of pathWords.entries())put(resourceOffset+224+index*4,value);
  for(const [offset,value] of [[0,843924564],[4,2],[8,generation],[12,1],[16,64],[20,0],[24,0],[28,0]])put(damageOffset+offset,value);
  for(const [index,value] of [844383565,2,generation,1,1000,9000,0,0,0,0,0,0].entries())put(metricsOffset+index*4,value);
  return packetLength;
}
function present(){
  if(host.__tetra_surface_host_v2_acquire_frame(handle,64,lease,6)!==0)throw new Error("acquire");
  const status=host.__tetra_surface_host_v2_present_damage(handle,packet,writePacket());
  if(status!==0)throw new Error("present:"+status);
}
async function readTextureRGBA(){
  if(!realDevice||!lastTexture)throw new Error("real WebGPU device/texture was not captured");
  if(!(configuredUsage&GPUTextureUsage.COPY_SRC))throw new Error("production swapchain texture is not COPY_SRC auditable");
  const bytesPerRow=256,buffer=realDevice.createBuffer({size:bytesPerRow*4,usage:GPUBufferUsage.COPY_DST|GPUBufferUsage.MAP_READ});
  const encoder=realDevice.createCommandEncoder();
  encoder.copyTextureToBuffer({texture:lastTexture},{buffer,bytesPerRow},{width:4,height:4,depthOrArrayLayers:1});
  realDevice.queue.submit([encoder.finish()]);await buffer.mapAsync(GPUMapMode.READ);
  const mapped=new Uint8Array(buffer.getMappedRange()),rgba=new Uint8Array(64);
  for(let y=0;y<4;y++)for(let x=0;x<4;x++){
    const source=y*bytesPerRow+x*4,target=(y*4+x)*4;
    if(configuredFormat==="bgra8unorm"){rgba[target]=mapped[source+2];rgba[target+1]=mapped[source+1];rgba[target+2]=mapped[source];rgba[target+3]=mapped[source+3];}
    else{rgba[target]=mapped[source];rgba[target+1]=mapped[source+1];rgba[target+2]=mapped[source+2];rgba[target+3]=mapped[source+3];}
  }
  buffer.unmap();buffer.destroy();return rgba;
}
(async()=>{
  stage="cpu-reference";present();present();present();
  for(let index=0;index<300&&!deviceRequested;index++)await new Promise(resolve=>setTimeout(resolve,10));
  if(!deviceRequested||typeof releaseDevice!=="function")throw new Error("production policy never requested the real device");
  const cpu=await (await fetch("./cpu-reference.json")).json();
  stage="device-release";releaseDevice();
  for(let index=0;index<300&&!states.some(state=>state.state==="ready");index++)await new Promise(resolve=>setTimeout(resolve,10));
  if(!states.some(state=>state.state==="ready"))throw new Error("real WebGPU device never became ready: "+JSON.stringify(states));
  stage="gpu-present";present();stage="gpu-readback";
  const gpu=Array.from(await readTextureRGBA()),equal=cpu.length===gpu.length&&cpu.every((value,index)=>value===gpu[index]);
  result.textContent="exit:0:"+JSON.stringify({device:true,format:configuredFormat,equal,cpu,gpu,states});
})().catch(error=>{result.textContent="error:"+stage+":"+String(error&&error.stack||error);});
</script></body></html>`
	if err := os.WriteFile(filepath.Join(tmp, "index.html"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}

	raw := runRealWebGPUPage(t, chromium, node, tmp)
	const prefix = "exit:0:"
	if !strings.HasPrefix(raw, prefix) {
		t.Fatalf("real WebGPU mixed resource/layer pixel run failed: %s", raw)
	}
	var evidence struct {
		Device bool    `json:"device"`
		Format string  `json:"format"`
		Equal  bool    `json:"equal"`
		CPU    []uint8 `json:"cpu"`
		GPU    []uint8 `json:"gpu"`
		States []struct {
			State      string `json:"state"`
			Diagnostic string `json:"diagnostic"`
		} `json:"states"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(raw, prefix)), &evidence); err != nil {
		t.Fatalf("decode real WebGPU mixed resource/layer evidence: %v\n%s", err, raw)
	}
	if !evidence.Device || evidence.Format == "" || !evidence.Equal || len(evidence.CPU) != 64 || len(evidence.GPU) != 64 {
		t.Fatalf("mixed resource/layer CPU/WebGPU pixels differ: format=%s cpu=%v gpu=%v states=%v", evidence.Format, evidence.CPU, evidence.GPU, evidence.States)
	}
	for _, state := range evidence.States {
		if state.Diagnostic != "" {
			t.Fatalf("real WebGPU mixed resource/layer diagnostic: %#v", state)
		}
	}
	if os.Getenv("TETRA_REAL_WEBGPU_PRESENTATION_E2E") == "1" {
		assertRealWebGPUPresentation(t, tmp, evidence.CPU)
	}
	t.Logf("real WebGPU mixed image/gradient/TPB1/group-affine format=%s matched %d canonical RGBA bytes", evidence.Format, len(evidence.GPU))
}

func assertRealWebGPUPresentation(t *testing.T, root string, expected []uint8) {
	t.Helper()
	file, err := os.Open(filepath.Join(root, "real-webgpu-presentation.png"))
	if err != nil {
		t.Fatalf("open real WebGPU presentation screenshot: %v", err)
	}
	defer file.Close()
	image, err := png.Decode(file)
	if err != nil {
		t.Fatalf("decode real WebGPU presentation screenshot: %v", err)
	}
	if image.Bounds().Dx() < 4 || image.Bounds().Dy() < 4 || len(expected) != 64 {
		t.Fatalf("real WebGPU presentation dimensions/reference invalid: screenshot=%v reference=%d", image.Bounds(), len(expected))
	}
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			red, green, blue, _ := image.At(image.Bounds().Min.X+x, image.Bounds().Min.Y+y).RGBA()
			at := (y*4 + x) * 4
			if uint8(red>>8) != expected[at] || uint8(green>>8) != expected[at+1] || uint8(blue>>8) != expected[at+2] {
				t.Fatalf("real WebGPU presented screenshot differs at (%d,%d): cpu=%v screenshot=[%d %d %d]",
					x, y, expected[at:at+4], uint8(red>>8), uint8(green>>8), uint8(blue>>8))
			}
		}
	}
}

func renderMixedResourceLayerCPUReference(t *testing.T, tmp string) []uint8 {
	t.Helper()
	source := `module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func put_word(bytes: inout []u8, index: Int, value: Int) -> Int
uses mem:
    let base: Int = index * 4
    bytes[base] = value % 256
    bytes[base + 1] = value / 256 % 256
    bytes[base + 2] = value / 65536 % 256
    bytes[base + 3] = value / 16777216 % 256
    return 0

func main() -> Int
uses alloc, capability, io, mem:
    var words: []i32 = core.make_i32(1024)
    var spans: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var opacity: []i32 = core.make_i32(1)
    opacity[0] = 128
    var empty: []i32 = core.make_i32(0)
    var transform: []i32 = core.make_i32(6)
    transform[0] = 65536
    transform[1] = 32768
    transform[3] = 65536
    transform[4] = 64
    var inner_transform: []i32 = core.make_i32(6)
    inner_transform[0] = 65536
    inner_transform[2] = 32768
    inner_transform[3] = 65536
    inner_transform[5] = 64
    var clip_path: []i32 = core.make_i32(18)
    clip_path[2] = 128
    clip_path[3] = 128
    var hash_index: Int = 0
    while hash_index < 8:
        clip_path[4 + hash_index] = 301 + hash_index * 17
        hash_index = hash_index + 1
    clip_path[12] = -1
    clip_path[13] = 2
    clip_path[16] = 128
    clip_path[17] = 128
    var image: []i32 = core.make_i32(18)
    image[2] = 256
    image[3] = 256
    image[4] = 3
    hash_index = 0
    while hash_index < 8:
        image[5 + hash_index] = 101 + hash_index * 17
        hash_index = hash_index + 1
    image[13] = 2
    image[14] = 2
    image[17] = 1
    var gradient: []i32 = core.make_i32(18)
    gradient[0] = 2
    gradient[3] = 256
    gradient[4] = 256
    gradient[7] = 256
    gradient[9] = -16776961
    gradient[11] = 65535
    gradient[12] = 65536
    gradient[13] = 1
    gradient[14] = 64
    gradient[15] = 64
    gradient[16] = 64
    gradient[17] = 64
    var fill_path: []i32 = core.make_i32(18)
    fill_path[2] = 128
    fill_path[3] = 128
    hash_index = 0
    while hash_index < 8:
        fill_path[4 + hash_index] = 301 + hash_index * 17
        hash_index = hash_index + 1
    fill_path[12] = -1
    fill_path[13] = 2
    fill_path[16] = 128
    fill_path[17] = 128
    var stroke_path: []i32 = core.make_i32(18)
    stroke_path[2] = 128
    stroke_path[3] = 128
    hash_index = 0
    while hash_index < 8:
        stroke_path[4 + hash_index] = 301 + hash_index * 17
        hash_index = hash_index + 1
    stroke_path[12] = -1
    stroke_path[13] = 64
    stroke_path[16] = 128
    stroke_path[17] = 128
    var glyph: []i32 = core.make_i32(21)
    glyph[2] = 256
    glyph[3] = 256
    glyph[4] = 7
    glyph[5] = 896
    glyph[6] = -1
    glyph[8] = 2
    glyph[9] = 41
    glyph[11] = 64
    glyph[15] = 41
    glyph[16] = 1
    glyph[17] = 64
    var border: []i32 = core.make_i32(13)
    border[2] = 256
    border[3] = 256
    border[4] = 64
    border[5] = 255
    border[8] = 255
    border[9] = 64
    border[10] = 64
    border[11] = 64
    border[12] = 64
    var shadow: []i32 = core.make_i32(15)
    shadow[0] = 128
    shadow[1] = 128
    shadow[2] = 64
    shadow[3] = 64
    shadow[4] = -1
    shadow[7] = 512
    shadow[9] = 2
    shadow[10] = 255
    shadow[11] = 64
    shadow[12] = 64
    shadow[13] = 64
    shadow[14] = 64
    if scene.display_list_begin(list, 31) != scene.error_ok():
        return 1
    if scene.display_list_append_words(list, scene.display_op_push_opacity(), scene.ref_none(), opacity) != scene.error_ok():
        return 1
    if scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty) != scene.error_ok():
        return 1
    if scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok():
        return 1
    if scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty) != scene.error_ok():
        return 1
    if scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), inner_transform) != scene.error_ok():
        return 1
    if scene.display_list_append_words(list, scene.display_op_clip_path(), scene.ref_none(), clip_path) != scene.error_ok():
        return 1
    if scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image) != scene.error_ok():
        return 1
    if scene.display_list_append_words(list, scene.display_op_gradient_rrect(), scene.ref_none(), gradient) != scene.error_ok():
        return 1
    if scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), fill_path) != scene.error_ok():
        return 1
    if scene.display_list_append_words(list, scene.display_op_stroke_path(), scene.ref_none(), stroke_path) != scene.error_ok():
        return 10
    if scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), glyph) != scene.error_ok():
        return 11
    if scene.display_list_append_words(list, scene.display_op_border_rrect(), scene.ref_none(), border) != scene.error_ok():
        return 12
    if scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow) != scene.error_ok():
        return 13
    if scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty) != scene.error_ok():
        return 14
    if scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty) != scene.error_ok():
        return 15
    if scene.display_list_append_words(list, scene.display_op_pop_layer(), scene.ref_none(), empty) != scene.error_ok():
        return 16
    if scene.display_list_commit(list) != scene.error_ok():
        return 17
    var resource_words: []i32 = core.make_i32(30)
    hash_index = 0
    while hash_index < 8:
        resource_words[hash_index] = 101 + hash_index * 17
        resource_words[15 + hash_index] = 301 + hash_index * 17
        hash_index = hash_index + 1
    resource_words[8] = 31
    resource_words[9] = 2
    resource_words[10] = 2
    resource_words[11] = 8
    resource_words[13] = 16
    resource_words[14] = cpu.image_format_bgra8_premultiplied()
    resource_words[23] = 31
    resource_words[24] = 2
    resource_words[25] = 2
    resource_words[27] = 16
    resource_words[28] = 88
    resource_words[29] = cpu.resource_format_path_blob()
    var resource_bytes: []u8 = core.make_u8(104)
    resource_bytes[0] = 20
    resource_bytes[1] = 30
    resource_bytes[2] = 40
    resource_bytes[3] = 128
    resource_bytes[4] = 45
    resource_bytes[5] = 55
    resource_bytes[6] = 65
    resource_bytes[7] = 255
    resource_bytes[8] = 75
    resource_bytes[9] = 85
    resource_bytes[10] = 95
    resource_bytes[11] = 255
    resource_bytes[12] = 105
    resource_bytes[13] = 115
    resource_bytes[14] = 125
    resource_bytes[15] = 255
    var path_words: []i32 = core.make_i32(22)
    path_words[0] = 826429524
    path_words[1] = 1
    path_words[4] = 128
    path_words[5] = 128
    path_words[6] = 4
    path_words[7] = 22
    path_words[8] = 1
    path_words[9] = 2
    path_words[12] = 2
    path_words[13] = 2
    path_words[14] = 128
    path_words[16] = 2
    path_words[17] = 2
    path_words[19] = 128
    path_words[20] = 6
    var path_index: Int = 0
    while path_index < path_words.len:
        let ignored: Int = put_word(resource_bytes, 4 + path_index, path_words[path_index])
        path_index = path_index + 1
    var glyph_words: []i32 = core.make_i32(11)
    glyph_words[0] = 7
    glyph_words[1] = 41
    glyph_words[2] = 896
    glyph_words[3] = 2
    glyph_words[4] = 2
    glyph_words[5] = 2
    glyph_words[7] = 2
    glyph_words[9] = 4
    glyph_words[10] = 31
    var glyph_bytes: []u8 = core.make_u8(4)
    glyph_bytes[0] = 255
    glyph_bytes[1] = 128
    glyph_bytes[2] = 64
    let resources: cpu.FrameResources = cpu.frame_resources(glyph_words, glyph_bytes, 1, resource_words, resource_bytes, 2)
    var pixels: []u8 = core.make_u8(64)
    var scratch: []u8 = core.make_u8(512)
    var clips: []i32 = core.make_i32(64)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 4, 4, 16)
    let render_status: Int = cpu.render(target, list, resources)
    if render_status != scene.error_ok():
        return 20 + render_status
    unsafe:
        let io_cap: cap.io = core.cap_io()
        if core.net_write(1, pixels, 0, pixels.len, io_cap) != pixels.len:
            return 3
    return 0
`
	sourceDir := filepath.Join(tmp, "app")
	if err := os.MkdirAll(sourceDir, 0o700); err != nil {
		t.Fatal(err)
	}
	sourcePath := filepath.Join(sourceDir, "main.t4")
	binaryPath := filepath.Join(tmp, "cpu-reference")
	if err := os.WriteFile(sourcePath, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	repoRoot := findRealWebGPURepoRoot(t)
	if _, err := compiler.BuildFileWithStatsOpt(sourcePath, binaryPath, "linux-x64", compiler.BuildOptions{
		DependencyRoots: []compiler.ModuleRoot{{Root: repoRoot}}, Jobs: 1,
	}); err != nil {
		t.Fatalf("build canonical CPU mixed-resource reference: %v", err)
	}
	raw, err := exec.Command(binaryPath).CombinedOutput()
	if err != nil {
		t.Fatalf("run canonical CPU mixed-resource reference: %v output=%v", err, raw)
	}
	if len(raw) != 64 {
		t.Fatalf("canonical CPU mixed-resource reference emitted %d bytes, want 64: %v", len(raw), raw)
	}
	for pixel := 0; pixel < len(raw); pixel += 4 {
		raw[pixel], raw[pixel+2] = raw[pixel+2], raw[pixel]
	}
	return append([]uint8(nil), raw...)
}

func findRealWebGPURepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		file := filepath.Join(dir, "packages/tetra-surface/lib/core/surface/scene.tetra")
		if _, err := os.Stat(file); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("repository root with go.mod not found")
		}
		dir = parent
	}
}

func runRealWebGPUPage(
	t *testing.T, chromium string, node string, root string, extraArgs ...string,
) string {
	t.Helper()
	server := httptest.NewServer(http.FileServer(http.Dir(root)))
	defer server.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	debugPort := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	profile, err := os.MkdirTemp(root, ".chromium-real-webgpu-")
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	browserArgs := []string{"--no-sandbox", "--disable-dev-shm-usage", "--enable-unsafe-webgpu",
		"--enable-logging=stderr", "--vmodule=*webgpu*=2,*dawn*=2",
		"--remote-debugging-port=" + strconv.Itoa(debugPort), "--user-data-dir=" + profile}
	if os.Getenv("TETRA_REAL_WEBGPU_DISABLE_VULKAN") == "1" {
		browserArgs = append(browserArgs, "--disable-vulkan")
	}
	if os.Getenv("TETRA_REAL_WEBGPU_HEADED") == "1" {
		ozone := os.Getenv("TETRA_REAL_WEBGPU_OZONE")
		if ozone == "" {
			ozone = "wayland"
		}
		if ozone != "wayland" && ozone != "x11" {
			t.Fatalf("unsupported TETRA_REAL_WEBGPU_OZONE=%q", ozone)
		}
		browserArgs = append(browserArgs, "--ozone-platform="+ozone)
	} else {
		browserArgs = append(browserArgs, "--headless")
	}
	browserArgs = append(browserArgs, extraArgs...)
	browserArgs = append(browserArgs, "about:blank")
	browser := exec.Command(chromium, browserArgs...)
	browser.Stderr = &stderr
	if err := browser.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = browser.Process.Kill()
		_, _ = browser.Process.Wait()
		time.Sleep(100 * time.Millisecond)
		_ = os.RemoveAll(profile)
	}()
	type target struct {
		Type                 string `json:"type"`
		URL                  string `json:"url"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	endpoint := ""
	client := &http.Client{Timeout: 250 * time.Millisecond}
	deadline := time.Now().Add(5 * time.Second)
	for endpoint == "" && time.Now().Before(deadline) {
		response, requestErr := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/list", debugPort))
		if requestErr == nil {
			var targets []target
			decodeErr := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&targets)
			_ = response.Body.Close()
			if decodeErr == nil {
				for _, candidate := range targets {
					if candidate.Type == "page" && candidate.URL == "about:blank" {
						endpoint = candidate.WebSocketDebuggerURL
						break
					}
				}
			}
		}
		if endpoint == "" {
			time.Sleep(25 * time.Millisecond)
		}
	}
	if endpoint == "" {
		t.Fatalf("real Chromium CDP endpoint did not become ready: %s", stderr.String())
	}
	repoRoot := filepath.Clean(filepath.Join("..", "..", "..", ".."))
	helper := filepath.Join(repoRoot, "scripts", "tools", "chromium_wait_result.mjs")
	scenario := ""
	command := exec.Command(node, helper, endpoint, "30000", scenario, server.URL+"/index.html")
	if os.Getenv("TETRA_REAL_WEBGPU_PRESENTATION_E2E") == "1" {
		scenario = "real-webgpu-presentation"
		command = exec.Command(node, helper, endpoint, "30000", scenario, server.URL+"/index.html")
		command.Env = append(os.Environ(),
			"TETRA_SURFACE_SCREENSHOT_PATH="+filepath.Join(root, "real-webgpu-presentation.png"),
			"TETRA_SURFACE_VIEWPORT_WIDTH=320", "TETRA_SURFACE_VIEWPORT_HEIGHT=240")
	}
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("real WebGPU browser helper failed: %v output=%q stderr=%q", err, output, stderr.String())
	}
	if logged := strings.TrimSpace(stderr.String()); logged != "" {
		t.Logf("real Chromium WebGPU stderr:\n%s", logged)
	}
	return strings.TrimSpace(string(output))
}
