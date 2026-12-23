package wasm32_web

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBrowserSurfaceHostV2ConsumesCanonicalDisplayListAfterControlledWebGPUPromotion(t *testing.T) {
	chromium, err := exec.LookPath("chromium")
	if err != nil {
		t.Skip("chromium not found; skipping real WebGPU promotion execution")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping compiler-owned CDP wait helper")
	}
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "loader.mjs"), LoaderModule("app.wasm"), 0o600); err != nil {
		t.Fatal(err)
	}
	page := `<!doctype html><html><body><pre id="result">started</pre><canvas id="surface"></canvas><script type="module">
import { createSurfaceHostV2BrowserBridge } from "./loader.mjs";
const result = document.querySelector("#result"), canvas = document.querySelector("#surface");
const memory = new WebAssembly.Memory({ initial: 2 });
const instanceRef = { instance: { exports: { memory } } };
const view = new DataView(memory.buffer), states = [];
let gpuSubmissions = 0, cpuPresents = 0, uploadedVertices = new Uint8Array(0), uploadedCompositeVertices = new Uint8Array(0), uploadedClipRecords = new Uint8Array(0), uploadedGradientRecords = new Uint8Array(0), uploadedGlyphRecords = new Uint8Array(0), uploadedGlyphMasks = new Uint8Array(0), uploadedShadowRecords = new Uint8Array(0), uploadedImageRecords = new Uint8Array(0), uploadedImagePixels = new Uint8Array(0), uploadedDrawCount = 0;
let shaderCode = "", pipelineDescriptor = null, compositePipelineDescriptor = null, uploadedBindGroup = null, uploadedCompositeBindGroup = null, boundBindGroup = null;
let createdBuffers = 0, destroyedBuffers = 0, createdTextures = 0, destroyedTextures = 0, failCommandEncoder = false;
const renderPasses = [];
const originalPutImageData = CanvasRenderingContext2D.prototype.putImageData;
CanvasRenderingContext2D.prototype.putImageData = function(...args) { cpuPresents++; return originalPutImageData.apply(this,args); };
const controlledEncoder = { beginRenderPass(descriptor) {
  const record = { descriptor, draws: [] }; renderPasses.push(record);
  return { setPipeline(pipeline) { record.pipeline = pipeline; }, setVertexBuffer() {},
    setBindGroup(index,bindGroup) { if(index === 0 && bindGroup && bindGroup.entries && bindGroup.entries.length >= 7) boundBindGroup = bindGroup; },
    draw(count,instances=1,firstVertex=0) { uploadedDrawCount = Math.max(uploadedDrawCount,count); record.draws.push({ count, instances, firstVertex }); }, end() {} };
}, finish() { return {}; } };
let loseControlledDevice;
const controlledLost = new Promise(resolve => { loseControlledDevice = resolve; });
const controlledDevice = {
  lost: controlledLost, destroy() {},
  createShaderModule(descriptor) { shaderCode += "\n" + descriptor.code; return {}; },
  createRenderPipeline(descriptor) { const stride=descriptor.vertex&&descriptor.vertex.buffers&&descriptor.vertex.buffers[0]&&descriptor.vertex.buffers[0].arrayStride; if(stride===72) pipelineDescriptor=descriptor; if(stride===56) compositePipelineDescriptor=descriptor; return { descriptor, getBindGroupLayout(index) { return { index }; } }; },
  createBuffer(descriptor) { createdBuffers++; let destroyed = false; return { usage: descriptor.usage, label: descriptor.label, destroy() { if(!destroyed) { destroyed = true; destroyedBuffers++; } } }; },
  createTexture(descriptor) { createdTextures++; let destroyed = false; return { descriptor, createView() { return { textureDescriptor: descriptor }; }, destroy() { if(!destroyed) { destroyed = true; destroyedTextures++; } } }; },
  createSampler(descriptor) { return { descriptor }; },
  createBindGroup(descriptor) { if(descriptor.entries && descriptor.entries.length >= 7) uploadedBindGroup = descriptor; if(descriptor.entries && descriptor.entries.some(entry=>entry.binding===8)) uploadedCompositeBindGroup = descriptor; return descriptor; },
  createCommandEncoder() { if(failCommandEncoder) throw new Error("controlled command encoder failure"); return controlledEncoder; },
  queue: { writeBuffer(buffer,offset,data) {
    const copy = new Uint8Array(data.buffer.slice(data.byteOffset,data.byteOffset+data.byteLength));
    if(buffer.label === "tetra-surface-webgpu-clip-records") uploadedClipRecords = copy;
    else if(buffer.label === "tetra-surface-webgpu-gradient-records") uploadedGradientRecords = copy;
    else if(buffer.label === "tetra-surface-webgpu-glyph-records") uploadedGlyphRecords = copy;
    else if(buffer.label === "tetra-surface-webgpu-glyph-masks") uploadedGlyphMasks = copy;
    else if(buffer.label === "tetra-surface-webgpu-shadow-records") uploadedShadowRecords = copy;
    else if(buffer.label === "tetra-surface-webgpu-image-records") uploadedImageRecords = copy;
    else if(buffer.label === "tetra-surface-webgpu-image-pixels") uploadedImagePixels = copy;
    else if(buffer.label === "tetra-surface-webgpu-composite-vertices") uploadedCompositeVertices = copy;
    else uploadedVertices = copy;
  }, submit() { gpuSubmissions++; } },
};
const controlledAdapter = { requestDevice() { return Promise.resolve(controlledDevice); } };
Object.defineProperty(navigator, "gpu", { configurable: true, value: {
  requestAdapter() { return Promise.resolve(controlledAdapter); },
  getPreferredCanvasFormat() { return "rgba8unorm"; },
} });
if (!globalThis.GPUBufferUsage) globalThis.GPUBufferUsage = { COPY_DST: 8, VERTEX: 32, STORAGE: 128 };
if (!globalThis.GPUTextureUsage) globalThis.GPUTextureUsage = { TEXTURE_BINDING: 4, RENDER_ATTACHMENT: 16 };
const controlledContext = { configure() {}, getCurrentTexture() { return { createView() { return {}; } }; } };
const originalGetContext = HTMLCanvasElement.prototype.getContext;
HTMLCanvasElement.prototype.getContext = function(kind,...args) {
  if(kind === "webgpu") return controlledContext;
  return originalGetContext.call(this,kind,...args);
};
const host = createSurfaceHostV2BrowserBridge(instanceRef, {
  canvas, synchronousPresent: true, enableWebGPU: true,
  frameLease: { ptr: 8192, capacity: 64, stride: 16 },
  gpuStateSink(state) { states.push(state); },
});
const spec = 0, out = 64, lease = 80, packet = 1024, generation = 29;
for (const [index, value] of [2,4*64,4*64,64,0,0,0,0].entries()) view.setInt32(spec+index*4,value,true);
if (host.__tetra_surface_host_v2_window_create(spec,8,out) !== 0) throw new Error("window create");
const handle = view.getInt32(out,true), put = (offset,value) => view.setInt32(packet+offset,value,true);
const align8 = value => (value+7)&~7;
function writePacket(rounded=false,invalidRounded=false,border=false,invalidBorder=false,roundedClipDepth=0,drawAfterRestore=false,gradient=false,invalidGradient=false,glyph=false,invalidGlyph=false,shadow=false,invalidShadow=false,image=false,invalidImage=false,path=false,invalidPath=false,pathCurve=0,pathClip=false,pathStroke=false,invalidStrokeWidth=false,fractionalStrokeWidth=false,packetScale=64,transformMode=0,groupOpacityDepth=0,deviceShadowRadius=0,extraAffineDraws=0,mixedAffineResources=false,innerAffineOpacity=false,mixedAffineResourcesWithPath=false,ancestorAffineOpacity=false,ancestorAffineClip=false,mixedAffineEffects=false,sequentialAffineLayerCount=0,nestedAffineLayerDepth=0) {
  const linePathWords=[826429524,1,0,0,128,128,4,22,1,2,0,0,2,2,128,0,2,2,0,128,6,0];
  const quadraticPathWords=[826429524,1,0,0,128,128,3,20,1,2,0,128,3,4,64,0,128,128,6,0];
  const cubicPathWords=[826429524,1,0,0,128,128,3,22,1,2,0,128,4,6,0,0,128,0,128,128,6,0];
  const externalControlPathWords=[826429524,1,0,0,128,128,3,20,1,2,0,128,3,4,-64,0,128,128,6,0];
  const pathWords=pathCurve===1?quadraticPathWords:pathCurve===2?cubicPathWords:pathCurve===3?externalControlPathWords:linePathWords;
  const roundedClipWords = [5,20,0,0,0,0,0,0,128,256,0,0,0,0,128,256,64,64,64,64];
  const nestedRoundedClipWords = [5,20,0,0,0,0,0,0,128,256,0,0,64,0,64,256,64,64,64,64];
  const pathClipWords = [6,30,0,0,0,0,0,0,128,128,0,0,0,0,128,128,301,318,335,352,369,386,403,invalidPath?421:420,-1,2,0,0,128,128];
  const clipWords = pathClip ? pathClipWords : roundedClipDepth > 0
    ? Array.from({length:roundedClipDepth},(_,index)=>index===0?roundedClipWords:nestedRoundedClipWords).flat()
    : [4,16,0,0,0,0,0,0,128,256,0,0,0,0,128,256];
  const transformWords = transformMode === 1
    ? [3,18,0,0,0,0,0,0,256,256,0,0,65536,0,0,65536,64,64]
    : transformMode === 2
    ? [3,18,0,0,0,0,0,0,256,256,0,0,65536,65536,0,65536,64,64]
    : transformMode === 3
    ? [3,18,0,0,0,0,0,0,256,256,0,0,131072,0,0,131072,64,64]
    : transformMode === 4
    ? [3,18,0,0,0,0,0,0,256,256,0,0,131072,0,0,65536,64,64]
    : transformMode === 5
    ? [3,18,0,0,0,0,0,0,256,256,0,0,65536,0,0,65536,64,64,
       3,18,0,0,0,0,0,0,256,256,0,0,131072,0,0,131072,0,0]
    : transformMode === 6
    ? [3,18,0,0,0,0,0,0,256,256,0,0,65536,65536,0,65536,2147483647,0]
    : [];
  const glyphExtent = packetScale === 128 ? 128 : 256;
  const resourceExtent = packetScale === 128 ? 128 : 256;
  const requestedShadowBlur = deviceShadowRadius < 0 ? 0 : deviceShadowRadius > 0 ? deviceShadowRadius*4096/packetScale
    : packetScale === 128 ? invalidShadow?544:256 : invalidShadow?1088:512;
  const shadowWords = packetScale === 128
    ? [15,27,0,0,0,0,0,0,128,128,0,0,64,64,64,64,-1,0,0,requestedShadowBlur,0,2,255,64,64,64,64]
    : [15,27,0,0,0,0,0,0,256,256,0,0,128,128,64,64,-1,0,0,requestedShadowBlur,0,2,255,64,64,64,64];
  const imageDrawWords = [17,30,0,0,0,0,0,0,resourceExtent,resourceExtent,0,0,0,0,resourceExtent,resourceExtent,3,101,118,135,152,169,186,203,invalidImage?221:220,2,2,0,16,1];
  const glyphDrawWords = [16,33,0,0,0,0,0,0,glyphExtent,glyphExtent,0,0,0,0,glyphExtent,glyphExtent,7,896,-1,0,2,41,0,64,0,0,0,invalidGlyph?42:41,1,64,0,0,0];
  const gradientDrawWords = [13,30,0,0,0,0,0,0,256,256,0,0,2,0,0,256,256,0,0,256,0,-16776961,0,65535,65536,1,64,64,64,64];
  const borderDrawWords = [14,25,0,0,0,0,0,0,256,256,0,0,0,0,256,256,64,255,0,0,255,64,64,64,64];
  const zeroBlurShadowWords = shadowWords.slice();
  zeroBlurShadowWords[12] = 64;
  zeroBlurShadowWords[13] = 64;
  zeroBlurShadowWords[19] = 0;
  const drawWords = pathStroke
    ? [12,30,0,0,0,0,0,0,128,128,0,0,0,0,128,128,301,318,335,352,369,386,403,invalidPath?421:420,-1,invalidStrokeWidth?0:fractionalStrokeWidth?32:64,0,0,128,128]
    : path
    ? [9,30,0,0,0,0,0,0,128,128,0,0,0,0,128,128,301,318,335,352,369,386,403,invalidPath?421:420,-1,2,0,0,128,128]
    : image
    ? imageDrawWords
    : shadow
    ? shadowWords
    : glyph
    ? glyphDrawWords
    : gradient
    ? invalidGradient ? [13,30,0,0,0,0,0,0,256,256,0,0,2,0,0,256,256,0,0,2,0,-16776961,0,65535,65536,1,64,64,64,64] : gradientDrawWords
    : border
    ? invalidBorder ? [14,25,0,0,0,0,0,0,256,256,0,0,0,0,256,256,32,255,0,0,255,64,64,64,64] : borderDrawWords
    : rounded
      ? [8,25,0,0,0,0,0,0,256,256,0,0,0,0,256,256,invalidRounded?2:1,255,0,0,255,64,64,64,64]
      : [7,20,0,0,0,0,0,0,256,256,0,0,0,0,256,256,255,0,0,255];
  const opacityDepth = groupOpacityDepth > 0 ? groupOpacityDepth : 1;
  const opacityWords = Array.from({length:opacityDepth},()=>[19,13,0,0,0,0,0,0,256,256,0,0,groupOpacityDepth>0||innerAffineOpacity||ancestorAffineOpacity?128:255]).flat();
  const popWords = Array.from({length:opacityDepth},()=>[20,12,0,0,0,0,0,0,256,256,0,0]).flat();
  const saveWords = [1,12,0,0,0,0,0,0,256,256,0,0];
  const restoreWords = [2,12,0,0,0,0,0,0,256,256,0,0];
  const optionalDrawWords = drawAfterRestore ? drawWords : [];
  const activeDrawWords = mixedAffineEffects ? [...imageDrawWords,...gradientDrawWords,...zeroBlurShadowWords,...borderDrawWords,...glyphDrawWords]
    : mixedAffineResourcesWithPath ? [...imageDrawWords,...[9,30,0,0,0,0,0,0,128,128,0,0,0,0,128,128,301,318,335,352,369,386,403,420,-1,2,0,0,128,128],...glyphDrawWords]
    : mixedAffineResources ? [...imageDrawWords,...glyphDrawWords]
    : Array.from({length:1+Number(extraAffineDraws||0)},(_,index)=>{
      const words=drawWords.slice();
      if(index===1&&image){words[6]=64;words[12]=64;}
      return words;
    }).flat();
  const sequentialAffineWords = Array.from({length:Number(sequentialAffineLayerCount||0)},()=>
    [...saveWords,...transformWords,...clipWords,...activeDrawWords,...restoreWords]).flat();
  const nestedAffinePrefixes = Array.from({length:Number(nestedAffineLayerDepth||0)},(_,index)=>
    [...saveWords,...(index%2===0?transformWords:[3,18,0,0,0,0,0,0,256,256,0,0,65536,0,65536,65536,128,0]),...clipWords]).flat();
  const nestedAffineWords = [...nestedAffinePrefixes,...activeDrawWords,
    ...Array.from({length:Number(nestedAffineLayerDepth||0)},()=>restoreWords).flat()];
  const scopedWords = nestedAffineLayerDepth > 0
    ? [...opacityWords,...nestedAffineWords,...popWords]
    : sequentialAffineLayerCount > 0
    ? [...opacityWords,...sequentialAffineWords,...popWords]
    : ancestorAffineClip
    ? [...opacityWords,...saveWords,...clipWords,...transformWords,...activeDrawWords,...restoreWords,...popWords]
    : ancestorAffineOpacity
    ? [...opacityWords,...saveWords,...transformWords,...clipWords,...activeDrawWords,...restoreWords,...popWords]
    : innerAffineOpacity
    ? [...saveWords,...transformWords,...clipWords,...opacityWords,...activeDrawWords,...popWords,...restoreWords]
    : groupOpacityDepth > 0
    ? [...saveWords,...clipWords,...opacityWords,...transformWords,...activeDrawWords,...optionalDrawWords,...popWords,...restoreWords]
    : [...opacityWords,...saveWords,...transformWords,...clipWords,...activeDrawWords,...restoreWords,...optionalDrawWords,...popWords];
  const commandWords = 11+scopedWords.length, displayLength = 24+(commandWords+2)*4, displayOffset = 256;
  const usesPath = path || pathClip || pathStroke || mixedAffineResourcesWithPath;
  const hasGlyphResources = glyph || mixedAffineResources || mixedAffineResourcesWithPath || mixedAffineEffects;
  const hasImageResources = image || mixedAffineResources || mixedAffineResourcesWithPath || mixedAffineEffects;
  const resourceLength = mixedAffineResourcesWithPath?312:mixedAffineResources||mixedAffineEffects?164:glyph?88:image?116:usesPath?100+pathWords.length*4:40;
  const resourceOffset = align8(displayOffset+displayLength), damageOffset = align8(resourceOffset+resourceLength);
  const metricsOffset = damageOffset+32, packetLength = metricsOffset+48;
  new Uint8Array(memory.buffer,packet,packetLength).fill(0);
  const logicalExtent = 4 * 4096 / packetScale;
  for (const [offset,value] of [[0,843600724],[4,2],[8,256],[12,packetLength],[20,handle],[24,generation],[28,logicalExtent],[32,logicalExtent],[36,packetScale],[40,generation],[44,5]]) put(offset,value);
  const sections=[[displayOffset,displayLength],[resourceOffset,resourceLength],[damageOffset,32],[metricsOffset,48],[packetLength,0]];
  for (let index=0;index<5;index++){put((13+index*2)*4,sections[index][0]);put((14+index*2)*4,sections[index][1]);}
  const activeDrawCommandCount = 1+Number(extraAffineDraws||0)+(mixedAffineEffects?4:mixedAffineResourcesWithPath?2:mixedAffineResources?1:0);
  const commandCount = nestedAffineLayerDepth > 0
    ? opacityDepth*2+Number(nestedAffineLayerDepth)*(2+transformWords.length/18+(roundedClipDepth>0?roundedClipDepth:1))+activeDrawCommandCount
    : sequentialAffineLayerCount > 0
    ? opacityDepth*2+Number(sequentialAffineLayerCount)*(2+transformWords.length/18+(roundedClipDepth>0?roundedClipDepth:1)+activeDrawCommandCount)
    : 3+opacityDepth*2+transformWords.length/18+(roundedClipDepth>0?roundedClipDepth:1)+(drawAfterRestore?1:0)+Number(extraAffineDraws||0)+(mixedAffineEffects?4:mixedAffineResourcesWithPath?2:mixedAffineResources?1:0);
  put(displayOffset,843859028);put(displayOffset+4,2);put(displayOffset+8,generation);put(displayOffset+12,commandWords);put(displayOffset+16,2);
  const words=[1145850956,generation,commandWords,commandCount,0,0,0,0,0,0,0,
    ...scopedWords];
  for(let index=0;index<words.length;index++)put(displayOffset+24+index*4,words[index]);
  put(displayOffset+24+commandWords*4,1145850956);put(displayOffset+28+commandWords*4,0);
  const imageResourceCount = mixedAffineResourcesWithPath ? 2 : hasImageResources || usesPath ? 1 : 0;
  const imageResourceBytes = mixedAffineResourcesWithPath ? 16+pathWords.length*4 : hasImageResources ? 16 : usesPath ? pathWords.length*4 : 0;
  for(const [offset,value] of [[0,844256084],[4,2],[8,generation],[12,hasGlyphResources?1:0],[16,11],[20,imageResourceCount],[24,15],[28,hasGlyphResources?4:0],[32,imageResourceBytes],[36,0]])put(resourceOffset+offset,value);
  if(hasGlyphResources){
    for(const [index,value] of [7,41,896,2,2,2,0,2,0,4,generation].entries())put(resourceOffset+40+index*4,value);
  }
  if(hasImageResources){
    const imageEntryOffset = mixedAffineResources || mixedAffineResourcesWithPath || mixedAffineEffects ? 84 : 40;
    for(const [index,value] of [101,118,135,152,169,186,203,220,generation,2,2,8,0,16,1].entries())put(resourceOffset+imageEntryOffset+index*4,value);
  }
  if(mixedAffineResourcesWithPath){
    for(const [index,value] of [301,318,335,352,369,386,403,420,generation,2,2,0,16,pathWords.length*4,2].entries())put(resourceOffset+144+index*4,value);
  }
  if(hasGlyphResources){
    const glyphPixelsOffset = mixedAffineResourcesWithPath ? 204 : mixedAffineResources || mixedAffineEffects ? 144 : 84;
    new Uint8Array(memory.buffer,packet+resourceOffset+glyphPixelsOffset,4).set([255,128,64,0]);
  }
  if(hasImageResources){
    const imagePixelsOffset = mixedAffineResourcesWithPath ? 208 : mixedAffineResources || mixedAffineEffects ? 148 : 100;
    new Uint8Array(memory.buffer,packet+resourceOffset+imagePixelsOffset,16).set([20,30,40,128,45,55,65,255,75,85,95,255,105,115,125,255]);
  }
  if(usesPath && !mixedAffineResourcesWithPath){
    for(const [index,value] of [301,318,335,352,369,386,403,420,generation,2,2,0,0,pathWords.length*4,2].entries())put(resourceOffset+40+index*4,value);
    for(const [index,value] of pathWords.entries())put(resourceOffset+100+index*4,value);
  }
  if(mixedAffineResourcesWithPath){
    for(const [index,value] of pathWords.entries())put(resourceOffset+224+index*4,value);
  }
  for(const [offset,value] of [[0,843924564],[4,2],[8,generation],[12,1],[16,64],[20,0],[24,0],[28,0]])put(damageOffset+offset,value);
  for(const [index,value] of [844383565,2,generation,1,1000,9000,0,0,0,0,0,0].entries())put(metricsOffset+index*4,value);
  const popWord = groupOpacityDepth > 0
    ? 11+saveWords.length+clipWords.length+opacityWords.length+transformWords.length+activeDrawWords.length+optionalDrawWords.length+popWords.length-12
    : commandWords-12;
  return { packetLength, popWord };
}
function present(unbalanced=false,rounded=false,invalidRounded=false,border=false,invalidBorder=false,roundedClipDepth=0,drawAfterRestore=false,gradient=false,invalidGradient=false,glyph=false,invalidGlyph=false,shadow=false,invalidShadow=false,image=false,invalidImage=false,path=false,invalidPath=false,pathCurve=0,pathClip=false,pathStroke=false,invalidStrokeWidth=false,fractionalStrokeWidth=false,packetScale=64,transformMode=0,groupOpacityDepth=0,deviceShadowRadius=0,extraAffineDraws=0,mixedAffineResources=false,innerAffineOpacity=false,mixedAffineResourcesWithPath=false,ancestorAffineOpacity=false,ancestorAffineClip=false,mixedAffineEffects=false,sequentialAffineLayerCount=0,nestedAffineLayerDepth=0){
  uploadedDrawCount=0;
  if(host.__tetra_surface_host_v2_acquire_frame(handle,64,lease,6)!==0)throw new Error("acquire");
  const encoded=writePacket(rounded,invalidRounded,border,invalidBorder,roundedClipDepth,drawAfterRestore,gradient,invalidGradient,glyph,invalidGlyph,shadow,invalidShadow,image,invalidImage,path,invalidPath,pathCurve,pathClip,pathStroke,invalidStrokeWidth,fractionalStrokeWidth,packetScale,transformMode,groupOpacityDepth,deviceShadowRadius,extraAffineDraws,mixedAffineResources,innerAffineOpacity,mixedAffineResourcesWithPath,ancestorAffineOpacity,ancestorAffineClip,mixedAffineEffects,sequentialAffineLayerCount,nestedAffineLayerDepth);
  if(unbalanced)put(256+24+encoded.popWord*4,1);
  const presentStatus=host.__tetra_surface_host_v2_present_damage(handle,packet,encoded.packetLength);
  if(presentStatus!==0)throw new Error("present:"+presentStatus);
}
(async()=>{
  new Uint8Array(memory.buffer,8192,64).fill(17);
  present();present();present();
  for(let index=0;index<200&&!states.some(state=>state.state==="ready");index++)await new Promise(resolve=>setTimeout(resolve,10));
  if(!states.some(state=>state.state==="ready"))throw new Error("real WebGPU device never became ready: "+JSON.stringify(states));
  const cpuBeforeGPU = cpuPresents;
  present(); await new Promise(resolve=>requestAnimationFrame(resolve));
  const gpuCanvas=document.querySelector("canvas[data-tetra-surface-webgpu]");
  if(!gpuCanvas)throw new Error("ready WebGPU device did not consume canonical DisplayList");
  if(gpuSubmissions !== 1)throw new Error("canonical DisplayList did not submit exactly one WebGPU frame: "+gpuSubmissions);
  const shaderFunctions=Array.from(shaderCode.matchAll(/\bfn\s+([A-Za-z_][A-Za-z0-9_]*)/g),match=>match[1]);
  const duplicateShaderFunctions=shaderFunctions.filter((name,index)=>shaderFunctions.indexOf(name)!==index);
  if(duplicateShaderFunctions.length!==0)throw new Error("duplicate WGSL functions:"+JSON.stringify(duplicateShaderFunctions));
  const fillView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
  if(uploadedVertices.byteLength !== 432 || uploadedDrawCount !== 6 || fillView.getFloat32(0,true) !== -1 || fillView.getFloat32(4,true) !== 1 ||
      fillView.getFloat32(8,true) !== 1 || fillView.getFloat32(12,true) !== 0 || fillView.getFloat32(16,true) !== 0 || fillView.getFloat32(20,true) !== 1 ||
      fillView.getInt32(24,true) !== 0 || fillView.getInt32(32,true) !== 256 || fillView.getUint32(56,true) !== 0 || fillView.getInt32(60,true) !== 0 ||
      fillView.getUint32(64,true) !== 0 || fillView.getUint32(68,true) !== 0 ||
      fillView.getFloat32(360,true) !== 0 || fillView.getFloat32(364,true) !== 1)throw new Error("canonical clipped fill vertex decode mismatch:"+JSON.stringify({
        bytes:uploadedVertices.byteLength,draw:uploadedDrawCount,p0:[fillView.getFloat32(0,true),fillView.getFloat32(4,true)],
        color:[fillView.getFloat32(8,true),fillView.getFloat32(12,true),fillView.getFloat32(16,true),fillView.getFloat32(20,true)],
        bounds:[fillView.getInt32(24,true),fillView.getInt32(32,true)],kind:fillView.getUint32(56,true),aux:fillView.getInt32(60,true),
        clip:[fillView.getUint32(64,true),fillView.getUint32(68,true)],p5:[fillView.getFloat32(360,true),fillView.getFloat32(364,true)]}));
	if(!shaderCode.includes("rounded_coverage") || !shaderCode.includes("integer_sqrt") ||
	    !shaderCode.includes("inner_radii") || !shaderCode.includes("active_clip_coverage") || !shaderCode.includes("clip_table") ||
	    !shaderCode.includes("gradient_amount") || !shaderCode.includes("srgb_linear_anchors") || !shaderCode.includes("gradient_table") ||
	    !shaderCode.includes("glyph_table") || !shaderCode.includes("glyph_mask_words") ||
	    !shaderCode.includes("shadow_mask") || !shaderCode.includes("shadow_table") ||
	    !pipelineDescriptor || pipelineDescriptor.vertex.buffers[0].arrayStride !== 72 ||
	    pipelineDescriptor.vertex.buffers[0].attributes.length !== 7 || uploadedClipRecords.byteLength !== 32 ||
	    uploadedGradientRecords.byteLength !== 48 || uploadedGlyphRecords.byteLength !== 48 || uploadedGlyphMasks.byteLength !== 4 ||
	    uploadedShadowRecords.byteLength !== 64 || !uploadedBindGroup || uploadedBindGroup.entries.length < 5 ||
	    boundBindGroup !== uploadedBindGroup)throw new Error("canonical rounded coverage pipeline mismatch");
  if(cpuPresents !== cpuBeforeGPU)throw new Error("supported WebGPU frame was also presented by CPU");
  const cpuBeforeUnbalanced = cpuPresents;
  present(true);
  if(gpuSubmissions !== 1 || cpuPresents !== cpuBeforeUnbalanced+1)throw new Error("unbalanced WebGPU list did not fail closed to CPU");
  const cpuBeforeSecondGPU = cpuPresents;
  present();
  if(gpuSubmissions !== 2 || cpuPresents !== cpuBeforeSecondGPU)throw new Error("valid frame did not return to WebGPU after fail-closed CPU frame");
  const cpuBeforeRoundedGPU = cpuPresents;
  present(false,true);
  if(gpuSubmissions !== 3 || cpuPresents !== cpuBeforeRoundedGPU)throw new Error("canonical rounded fill did not submit through WebGPU without CPU double-present");
  const roundedView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
  if(uploadedVertices.byteLength !== 432 || uploadedDrawCount !== 6 || roundedView.getInt32(24,true) !== 0 ||
      roundedView.getInt32(32,true) !== 256 || roundedView.getInt32(40,true) !== 64 || roundedView.getInt32(44,true) !== 64 ||
      roundedView.getInt32(48,true) !== 64 || roundedView.getInt32(52,true) !== 64 || roundedView.getUint32(56,true) !== 1 || roundedView.getInt32(60,true) !== 0)
    throw new Error("canonical rounded fill parameters did not reach the WebGPU shader");
  const cpuBeforeInvalidRounded = cpuPresents;
  present(false,true,true);
  if(gpuSubmissions !== 3 || cpuPresents !== cpuBeforeInvalidRounded+1)throw new Error("malformed rounded fill did not fail closed to CPU");
  const cpuBeforeRoundedRecovery = cpuPresents;
  present(false,true);
  if(gpuSubmissions !== 4 || cpuPresents !== cpuBeforeRoundedRecovery)throw new Error("valid rounded fill did not recover WebGPU after fail-closed frame");
  const cpuBeforeBorderGPU = cpuPresents;
  present(false,false,false,true);
  if(gpuSubmissions !== 5 || cpuPresents !== cpuBeforeBorderGPU)throw new Error("canonical rounded border did not submit through WebGPU without CPU double-present");
  const borderView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
  if(uploadedVertices.byteLength !== 432 || uploadedDrawCount !== 6 || borderView.getInt32(40,true) !== 64 ||
      borderView.getInt32(44,true) !== 64 || borderView.getInt32(48,true) !== 64 || borderView.getInt32(52,true) !== 64 ||
      borderView.getUint32(56,true) !== 2 || borderView.getInt32(60,true) !== 64)
    throw new Error("canonical rounded border parameters did not reach the WebGPU shader");
  const cpuBeforeInvalidBorder = cpuPresents;
  present(false,false,false,true,true);
  if(gpuSubmissions !== 5 || cpuPresents !== cpuBeforeInvalidBorder+1)throw new Error("fractional-device rounded border did not fail closed to CPU");
  const cpuBeforeBorderRecovery = cpuPresents;
  present(false,false,false,true);
  if(gpuSubmissions !== 6 || cpuPresents !== cpuBeforeBorderRecovery)throw new Error("valid rounded border did not recover WebGPU after fail-closed frame");
  const cpuBeforeRoundedClipGPU = cpuPresents;
  present(false,true,false,false,false,1);
  if(gpuSubmissions !== 7 || cpuPresents !== cpuBeforeRoundedClipGPU)
    throw new Error("canonical rounded clip did not submit through WebGPU without CPU double-present");
  const roundedClipView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
  const roundedClipRecords = new DataView(uploadedClipRecords.buffer,uploadedClipRecords.byteOffset,uploadedClipRecords.byteLength);
  if(uploadedVertices.byteLength !== 432 || uploadedDrawCount !== 6 || roundedClipView.getUint32(64,true) !== 0 ||
      roundedClipView.getUint32(68,true) !== 1 || uploadedClipRecords.byteLength !== 32 || roundedClipRecords.getInt32(0,true) !== 0 ||
      roundedClipRecords.getInt32(4,true) !== 0 || roundedClipRecords.getInt32(8,true) !== 128 || roundedClipRecords.getInt32(12,true) !== 256 ||
      roundedClipRecords.getInt32(16,true) !== 64 || roundedClipRecords.getInt32(20,true) !== 64 ||
      roundedClipRecords.getInt32(24,true) !== 64 || roundedClipRecords.getInt32(28,true) !== 64)
    throw new Error("canonical rounded clip parameters did not reach the WebGPU shader");
  const cpuBeforeNestedRoundedClip = cpuPresents;
  present(false,true,false,false,false,2);
  if(gpuSubmissions !== 8 || cpuPresents !== cpuBeforeNestedRoundedClip)
    throw new Error("nested rounded clips did not submit through WebGPU");
  const nestedClipView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
  const nestedClipRecords = new DataView(uploadedClipRecords.buffer,uploadedClipRecords.byteOffset,uploadedClipRecords.byteLength);
  if(nestedClipView.getUint32(64,true) !== 0 || nestedClipView.getUint32(68,true) !== 2 || uploadedClipRecords.byteLength !== 64 ||
      nestedClipRecords.getInt32(32,true) !== 64 || nestedClipRecords.getInt32(36,true) !== 0 ||
      nestedClipRecords.getInt32(40,true) !== 128 || nestedClipRecords.getInt32(44,true) !== 256)
    throw new Error("nested rounded clip table mismatch");
  const cpuBeforeRestoreClip = cpuPresents;
  present(false,true,false,false,false,1,true);
  if(gpuSubmissions !== 9 || cpuPresents !== cpuBeforeRestoreClip || uploadedDrawCount !== 12)
    throw new Error("rounded clip save/restore did not submit two scoped primitives");
	const restoreClipView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	if(restoreClipView.getUint32(64,true) !== 0 || restoreClipView.getUint32(68,true) !== 1 ||
	    restoreClipView.getUint32(496,true) !== 0 || restoreClipView.getUint32(500,true) !== 0)
	  throw new Error("rounded clip restore did not truncate the active clip range");
  const cpuBeforeEightRoundedClips = cpuPresents;
  present(false,true,false,false,false,8);
  if(gpuSubmissions !== 10 || cpuPresents !== cpuBeforeEightRoundedClips || uploadedClipRecords.byteLength !== 256)
    throw new Error("bounded depth-eight rounded clips did not submit through WebGPU");
  const cpuBeforeNineRoundedClips = cpuPresents;
  present(false,true,false,false,false,9);
  if(gpuSubmissions !== 10 || cpuPresents !== cpuBeforeNineRoundedClips+1)
    throw new Error("ninth rounded clip did not fail closed to CPU");
  const cpuBeforeRoundedClipRecovery = cpuPresents;
	present(false,true,false,false,false,1);
	if(gpuSubmissions !== 11 || cpuPresents !== cpuBeforeRoundedClipRecovery)
	  throw new Error("valid rounded clip did not recover WebGPU after fail-closed frame");
	const cpuBeforeGradient = cpuPresents;
	present(false,false,false,false,false,0,false,true);
	if(gpuSubmissions !== 12 || cpuPresents !== cpuBeforeGradient)
	  throw new Error("canonical aligned rounded gradient did not submit through WebGPU");
	const gradientVertexView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const gradientRecordView = new DataView(uploadedGradientRecords.buffer,uploadedGradientRecords.byteOffset,uploadedGradientRecords.byteLength);
	if(uploadedVertices.byteLength !== 432 || uploadedDrawCount !== 6 || gradientVertexView.getUint32(56,true) !== 3 ||
	    gradientVertexView.getInt32(60,true) !== 0 || gradientVertexView.getInt32(40,true) !== 64 ||
	    uploadedGradientRecords.byteLength !== 48 || gradientRecordView.getInt32(0,true) !== 0 ||
	    gradientRecordView.getInt32(4,true) !== 0 || gradientRecordView.getInt32(8,true) !== 256 ||
	    gradientRecordView.getInt32(12,true) !== 0 || gradientRecordView.getInt32(16,true) !== -16776961 ||
	    gradientRecordView.getInt32(20,true) !== 65535 || gradientRecordView.getInt32(24,true) !== 0 ||
	    gradientRecordView.getInt32(28,true) !== 65536 || gradientRecordView.getInt32(32,true) !== 255)
	  throw new Error("canonical gradient parameters did not reach the WebGPU shader");
	const cpuBeforeInvalidGradient = cpuPresents;
	present(false,false,false,false,false,0,false,true,true);
	if(gpuSubmissions !== 12 || cpuPresents !== cpuBeforeInvalidGradient+1)
	  throw new Error("fractional-device gradient endpoint did not fail closed to CPU");
	const cpuBeforeGradientRecovery = cpuPresents;
	present(false,false,false,false,false,0,false,true);
	if(gpuSubmissions !== 13 || cpuPresents !== cpuBeforeGradientRecovery)
	  throw new Error("valid gradient did not recover WebGPU after fail-closed frame");
	const cpuBeforeGlyph = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,true);
	if(gpuSubmissions !== 14 || cpuPresents !== cpuBeforeGlyph)
	  throw new Error("canonical generation-bound glyph mask did not submit through WebGPU");
	const glyphVertexView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const glyphRecordView = new DataView(uploadedGlyphRecords.buffer,uploadedGlyphRecords.byteOffset,uploadedGlyphRecords.byteLength);
	if(uploadedVertices.byteLength !== 864 || uploadedDrawCount !== 12 || glyphVertexView.getUint32(56,true) !== 4 ||
	    glyphVertexView.getInt32(60,true) !== 0 || glyphVertexView.getFloat32(0,true) !== -1 || glyphVertexView.getFloat32(4,true) !== 0 ||
	    glyphVertexView.getUint32(488,true) !== 4 || glyphVertexView.getInt32(492,true) !== 1 ||
	    uploadedGlyphRecords.byteLength !== 96 || glyphRecordView.getInt32(0,true) !== 0 || glyphRecordView.getInt32(4,true) !== 2 ||
	    glyphRecordView.getInt32(8,true) !== 2 || glyphRecordView.getInt32(12,true) !== 4 ||
	    glyphRecordView.getInt32(16,true) !== 2 || glyphRecordView.getInt32(20,true) !== 2 ||
	    glyphRecordView.getInt32(24,true) !== 2 || glyphRecordView.getInt32(28,true) !== 0 ||
	    glyphRecordView.getInt32(32,true) !== -1 || glyphRecordView.getInt32(36,true) !== 255 ||
	    glyphRecordView.getInt32(48,true) !== 1 || glyphRecordView.getInt32(52,true) !== 2 ||
	    glyphRecordView.getInt32(56,true) !== 3 || glyphRecordView.getInt32(60,true) !== 4 ||
	    uploadedGlyphMasks.byteLength !== 4 || uploadedGlyphMasks[0] !== 255 || uploadedGlyphMasks[1] !== 128 ||
	    uploadedGlyphMasks[2] !== 64 || uploadedGlyphMasks[3] !== 0)
	  throw new Error("canonical glyph record or mask upload mismatch");
	const cpuBeforeInvalidGlyph = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,true,true);
	if(gpuSubmissions !== 14 || cpuPresents !== cpuBeforeInvalidGlyph+1)
	  throw new Error("missing glyph mask did not fail closed to CPU");
	const cpuBeforeGlyphRecovery = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,true);
	if(gpuSubmissions !== 15 || cpuPresents !== cpuBeforeGlyphRecovery)
	  throw new Error("valid glyph mask did not recover WebGPU after fail-closed frame");
	const cpuBeforeShadow = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,true);
	if(gpuSubmissions !== 16 || cpuPresents !== cpuBeforeShadow)
	  throw new Error("canonical aligned radius-eight shadow did not submit through WebGPU");
	const shadowVertexView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const shadowRecordView = new DataView(uploadedShadowRecords.buffer,uploadedShadowRecords.byteOffset,uploadedShadowRecords.byteLength);
	if(uploadedVertices.byteLength !== 432 || uploadedDrawCount !== 6 || shadowVertexView.getUint32(56,true) !== 5 ||
	    shadowVertexView.getInt32(60,true) !== 0 || uploadedShadowRecords.byteLength !== 64 ||
	    shadowRecordView.getInt32(0,true) !== 128 || shadowRecordView.getInt32(4,true) !== 128 ||
	    shadowRecordView.getInt32(8,true) !== 192 || shadowRecordView.getInt32(12,true) !== 192 ||
	    shadowRecordView.getInt32(16,true) !== 64 || shadowRecordView.getInt32(20,true) !== 64 ||
	    shadowRecordView.getInt32(24,true) !== 64 || shadowRecordView.getInt32(28,true) !== 64 ||
	    shadowRecordView.getInt32(32,true) !== 0 || shadowRecordView.getInt32(36,true) !== 0 ||
	    shadowRecordView.getInt32(40,true) !== 4 || shadowRecordView.getInt32(44,true) !== 4 ||
	    shadowRecordView.getInt32(48,true) !== -1 || shadowRecordView.getInt32(52,true) !== 255 ||
	    shadowRecordView.getInt32(56,true) !== 8)
	  throw new Error("canonical shadow parameters did not reach the WebGPU shader");
	const cpuBeforeInvalidShadow = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,true,true);
	if(gpuSubmissions !== 16 || cpuPresents !== cpuBeforeInvalidShadow+1)
	  throw new Error("radius-seventeen shadow did not fail closed to CPU");
	const cpuBeforeShadowRecovery = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,true);
	if(gpuSubmissions !== 17 || cpuPresents !== cpuBeforeShadowRecovery)
	  throw new Error("valid shadow did not recover WebGPU after radius-seventeen fallback");
	const cpuBeforeImage = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,true);
	if(gpuSubmissions !== 18 || cpuPresents !== cpuBeforeImage)
	  throw new Error("canonical generation-bound image did not submit through WebGPU");
	const imageVertexView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const imageRecordView = new DataView(uploadedImageRecords.buffer,uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	const expectedImagePixels = [20,30,40,128,45,55,65,255,75,85,95,255,105,115,125,255];
	if(!shaderCode.includes("image_table") || !shaderCode.includes("image_pixel_words") || !shaderCode.includes("image_byte") ||
	    !uploadedBindGroup || uploadedBindGroup.entries.length !== 7 ||
	    uploadedVertices.byteLength !== 432 || uploadedDrawCount !== 6 || imageVertexView.getUint32(56,true) !== 6 ||
	    imageVertexView.getInt32(60,true) !== 0 || uploadedImageRecords.byteLength !== 48 ||
	    imageRecordView.getInt32(0,true) !== 0 || imageRecordView.getInt32(4,true) !== 0 ||
	    imageRecordView.getInt32(8,true) !== 256 || imageRecordView.getInt32(12,true) !== 256 ||
	    imageRecordView.getInt32(16,true) !== 2 || imageRecordView.getInt32(20,true) !== 2 ||
	    imageRecordView.getInt32(24,true) !== 8 || imageRecordView.getInt32(28,true) !== 0 ||
	    imageRecordView.getInt32(32,true) !== 255 || imageRecordView.getInt32(36,true) !== 0 ||
	    imageRecordView.getInt32(40,true) !== 0 || imageRecordView.getInt32(44,true) !== 0 ||
	    uploadedImagePixels.byteLength !== 16 || expectedImagePixels.some((value,index)=>uploadedImagePixels[index] !== value))
	  throw new Error("canonical image record or pixels upload mismatch");
	const cpuBeforeInvalidImage = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,true,true);
	if(gpuSubmissions !== 18 || cpuPresents !== cpuBeforeInvalidImage+1)
	  throw new Error("missing image resource did not fail closed to CPU");
	const cpuBeforeImageRecovery = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,true);
	if(gpuSubmissions !== 19 || cpuPresents !== cpuBeforeImageRecovery)
	  throw new Error("valid image did not recover WebGPU after fail-closed frame");
	const cpuBeforePath = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,true);
	if(gpuSubmissions !== 20 || cpuPresents !== cpuBeforePath)
	  throw new Error("canonical generation-bound PathBlob fill did not submit through WebGPU:"+JSON.stringify(states.slice(-3)));
	const pathVertexView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const pathRecordView = new DataView(uploadedImageRecords.buffer,uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	const pathWordView = new DataView(uploadedImagePixels.buffer,uploadedImagePixels.byteOffset,uploadedImagePixels.byteLength);
	if(!shaderCode.includes("path_coverage") || !shaderCode.includes("path_edge_winding") ||
	    !uploadedBindGroup || uploadedBindGroup.entries.length !== 7 ||
	    uploadedVertices.byteLength !== 432 || uploadedDrawCount !== 6 || pathVertexView.getUint32(56,true) !== 7 ||
	    pathVertexView.getInt32(60,true) !== 0 || uploadedImageRecords.byteLength !== 48 ||
	    pathRecordView.getInt32(0,true) !== 0 || pathRecordView.getInt32(4,true) !== 0 ||
	    pathRecordView.getInt32(8,true) !== 128 || pathRecordView.getInt32(12,true) !== 128 ||
	    pathRecordView.getInt32(16,true) !== 0 || pathRecordView.getInt32(20,true) !== 22 ||
	    pathRecordView.getInt32(24,true) !== 2 || pathRecordView.getInt32(28,true) !== 4 ||
	    pathRecordView.getInt32(32,true) !== -1 || pathRecordView.getInt32(36,true) !== 255 ||
	    uploadedImagePixels.byteLength !== 88 || pathWordView.getInt32(0,true) !== 826429524 ||
	    pathWordView.getInt32(24,true) !== 4 || pathWordView.getInt32(28,true) !== 22)
	  throw new Error("canonical PathBlob record or words upload mismatch");
	const cpuBeforeInvalidPath = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,true,true);
	if(gpuSubmissions !== 20 || cpuPresents !== cpuBeforeInvalidPath+1)
	  throw new Error("missing PathBlob resource did not fail closed to CPU");
	const cpuBeforePathRecovery = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,true);
	if(gpuSubmissions !== 21 || cpuPresents !== cpuBeforePathRecovery)
	  throw new Error("valid PathBlob fill did not recover WebGPU after fail-closed frame");
	const cpuBeforeQuadraticPath = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,true,false,1);
	if(gpuSubmissions !== 22 || cpuPresents !== cpuBeforeQuadraticPath)
	  throw new Error("canonical quadratic PathBlob fill did not submit through WebGPU");
	const quadraticRecordView = new DataView(uploadedImageRecords.buffer,uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	const quadraticWordView = new DataView(uploadedImagePixels.buffer,uploadedImagePixels.byteOffset,uploadedImagePixels.byteLength);
	if(!shaderCode.includes("path_quadratic_coordinate") || quadraticRecordView.getInt32(20,true) !== 20 ||
	    quadraticRecordView.getInt32(28,true) !== 3 || uploadedImagePixels.byteLength !== 80 ||
	    quadraticWordView.getInt32(24,true) !== 3 || quadraticWordView.getInt32(28,true) !== 20 ||
	    quadraticWordView.getInt32(48,true) !== 3 || quadraticWordView.getInt32(52,true) !== 4)
	  throw new Error("canonical quadratic PathBlob record or words mismatch");
	const cpuBeforeCubicPath = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,true,false,2);
	if(gpuSubmissions !== 23 || cpuPresents !== cpuBeforeCubicPath)
	  throw new Error("canonical cubic PathBlob fill did not submit through WebGPU");
	const cubicRecordView = new DataView(uploadedImageRecords.buffer,uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	const cubicWordView = new DataView(uploadedImagePixels.buffer,uploadedImagePixels.byteOffset,uploadedImagePixels.byteLength);
	if(!shaderCode.includes("path_cubic_coordinate") || cubicRecordView.getInt32(20,true) !== 22 ||
	    cubicRecordView.getInt32(28,true) !== 3 || uploadedImagePixels.byteLength !== 88 ||
	    cubicWordView.getInt32(24,true) !== 3 || cubicWordView.getInt32(28,true) !== 22 ||
	    cubicWordView.getInt32(48,true) !== 4 || cubicWordView.getInt32(52,true) !== 6)
	  throw new Error("canonical cubic PathBlob record or words mismatch");
	const cpuBeforeExternalControlPath = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,true,false,3);
	if(gpuSubmissions !== 24 || cpuPresents !== cpuBeforeExternalControlPath)
	  throw new Error("canonical out-of-view PathBlob control point did not submit through WebGPU");
	const externalControlWordView = new DataView(uploadedImagePixels.buffer,uploadedImagePixels.byteOffset,uploadedImagePixels.byteLength);
	if(uploadedImagePixels.byteLength !== 80 || externalControlWordView.getInt32(56,true) !== -64 ||
	    externalControlWordView.getInt32(64,true) !== 128 || externalControlWordView.getInt32(68,true) !== 128)
	  throw new Error("canonical out-of-view PathBlob control record mismatch");
	const cpuBeforePathClip = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,false,false,0,true);
	if(gpuSubmissions !== 25 || cpuPresents !== cpuBeforePathClip)
	  throw new Error("canonical generation-bound PathBlob clip did not submit through WebGPU");
	const pathClipView = new DataView(uploadedClipRecords.buffer,uploadedClipRecords.byteOffset,uploadedClipRecords.byteLength);
	if(!shaderCode.includes("path_clip_coverage") || uploadedClipRecords.byteLength !== 32 ||
	    pathClipView.getInt32(16,true) !== -1 || pathClipView.getInt32(20,true) !== 0 ||
	    uploadedImageRecords.byteLength !== 48 || uploadedImagePixels.byteLength !== 88)
	  throw new Error("canonical PathBlob clip record mismatch");
	const cpuBeforeScopedPathClip = cpuPresents;
	present(false,false,false,false,false,0,true,false,false,false,false,false,false,false,false,false,false,0,true);
	const scopedPathClipVertices = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	if(gpuSubmissions !== 26 || cpuPresents !== cpuBeforeScopedPathClip || uploadedVertices.byteLength !== 864 ||
	    scopedPathClipVertices.getUint32(68,true) !== 1 || scopedPathClipVertices.getUint32(500,true) !== 0)
	  throw new Error("save/restore did not scope canonical PathBlob clip exactly");
	const cpuBeforeInvalidPathClip = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,false,true,0,true);
	if(gpuSubmissions !== 26 || cpuPresents !== cpuBeforeInvalidPathClip+1)
	  throw new Error("missing PathBlob clip resource did not fail closed to CPU");
	const cpuBeforePathClipRecovery = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,false,false,0,true);
	if(gpuSubmissions !== 27 || cpuPresents !== cpuBeforePathClipRecovery)
	  throw new Error("valid PathBlob clip did not recover WebGPU after fail-closed frame");
	const cpuBeforePathStroke = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,false,false,0,false,true);
	if(gpuSubmissions !== 28 || cpuPresents !== cpuBeforePathStroke)
	  throw new Error("canonical generation-bound PathBlob stroke did not submit through WebGPU");
	const pathStrokeVertexView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const pathStrokeRecordView = new DataView(uploadedImageRecords.buffer,uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	if(!shaderCode.includes("path_stroke_coverage") || !shaderCode.includes("path_stroke_segment_hit") ||
	    uploadedVertices.byteLength !== 432 || uploadedDrawCount !== 6 ||
	    pathStrokeVertexView.getFloat32(144,true) !== 0 || pathStrokeVertexView.getFloat32(148,true) !== -0.5 ||
	    pathStrokeVertexView.getUint32(56,true) !== 8 || pathStrokeVertexView.getInt32(60,true) !== 0 ||
	    uploadedImageRecords.byteLength !== 48 || pathStrokeRecordView.getInt32(0,true) !== 0 ||
	    pathStrokeRecordView.getInt32(4,true) !== 0 || pathStrokeRecordView.getInt32(8,true) !== 128 ||
	    pathStrokeRecordView.getInt32(12,true) !== 128 || pathStrokeRecordView.getInt32(16,true) !== 0 ||
	    pathStrokeRecordView.getInt32(20,true) !== 22 || pathStrokeRecordView.getInt32(24,true) !== 0 ||
	    pathStrokeRecordView.getInt32(28,true) !== 4 || pathStrokeRecordView.getInt32(32,true) !== -1 ||
	    pathStrokeRecordView.getInt32(36,true) !== 255 || pathStrokeRecordView.getInt32(40,true) !== 32 ||
	    pathStrokeRecordView.getInt32(44,true) !== 3)
	  throw new Error("canonical PathBlob stroke record mismatch:"+JSON.stringify({
	    shader:shaderCode.includes("path_stroke_coverage")&&shaderCode.includes("path_stroke_segment_hit"),
	    vertexBytes:uploadedVertices.byteLength,draw:uploadedDrawCount,
	    point:[pathStrokeVertexView.getFloat32(144,true),pathStrokeVertexView.getFloat32(148,true)],
	    kind:pathStrokeVertexView.getUint32(56,true),aux:pathStrokeVertexView.getInt32(60,true),
	    recordBytes:uploadedImageRecords.byteLength,
	    record:Array.from({length:12},(_,index)=>pathStrokeRecordView.getInt32(index*4,true))
	  }));
	const cpuBeforeInvalidStrokeWidth = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,false,false,0,false,true,true);
	if(gpuSubmissions !== 28 || cpuPresents !== cpuBeforeInvalidStrokeWidth+1)
	  throw new Error("zero-width PathBlob stroke did not fail closed to CPU");
	const cpuBeforeStrokeWidthRecovery = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,false,false,0,false,true);
	if(gpuSubmissions !== 29 || cpuPresents !== cpuBeforeStrokeWidthRecovery)
	  throw new Error("valid PathBlob stroke did not recover WebGPU after invalid width");
	const cpuBeforeInvalidPathStroke = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,false,true,0,false,true);
	if(gpuSubmissions !== 29 || cpuPresents !== cpuBeforeInvalidPathStroke+1)
	  throw new Error("missing PathBlob stroke resource did not fail closed to CPU");
	const cpuBeforePathStrokeRecovery = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,false,false,0,false,true);
	if(gpuSubmissions !== 30 || cpuPresents !== cpuBeforePathStrokeRecovery)
	  throw new Error("valid PathBlob stroke did not recover WebGPU after missing resource");
	const cpuBeforeFractionalPathStroke = cpuPresents;
	present(false,false,false,false,false,0,false,false,false,false,false,false,false,false,false,false,false,0,false,true,false,true);
	const fractionalPathStrokeRecord = new DataView(uploadedImageRecords.buffer,uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	if(gpuSubmissions !== 31 || cpuPresents !== cpuBeforeFractionalPathStroke || fractionalPathStrokeRecord.getInt32(40,true) !== 16)
	  throw new Error("canonical half-pixel PathBlob stroke did not submit through WebGPU");
	const cpuBeforeScaleTwoGlyph = cpuPresents;
	const scaleTwoGlyphArgs = Array(23).fill(false);
	scaleTwoGlyphArgs[5] = 0;
	scaleTwoGlyphArgs[9] = true;
	scaleTwoGlyphArgs[17] = 0;
	scaleTwoGlyphArgs[22] = 128;
	present(...scaleTwoGlyphArgs);
	const scaleTwoGlyphVertexView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const scaleTwoGlyphRecordView = new DataView(uploadedGlyphRecords.buffer,uploadedGlyphRecords.byteOffset,uploadedGlyphRecords.byteLength);
	if(gpuSubmissions !== 32 || cpuPresents !== cpuBeforeScaleTwoGlyph)
	  throw new Error("canonical scale-two glyph masks did not submit through WebGPU");
	if(!shaderCode.includes("glyph_source_coordinate") || uploadedVertices.byteLength !== 864 || uploadedDrawCount !== 12 ||
	    scaleTwoGlyphVertexView.getFloat32(0,true) !== -1 || scaleTwoGlyphVertexView.getFloat32(4,true) !== 1 ||
	    scaleTwoGlyphVertexView.getFloat32(144,true) !== 1 || scaleTwoGlyphVertexView.getFloat32(148,true) !== -1 ||
	    uploadedGlyphRecords.byteLength !== 96 || scaleTwoGlyphRecordView.getInt32(0,true) !== 0 ||
	    scaleTwoGlyphRecordView.getInt32(4,true) !== 0 || scaleTwoGlyphRecordView.getInt32(8,true) !== 4 ||
	    scaleTwoGlyphRecordView.getInt32(12,true) !== 4 || scaleTwoGlyphRecordView.getInt32(16,true) !== 2 ||
	    scaleTwoGlyphRecordView.getInt32(20,true) !== 2 || scaleTwoGlyphRecordView.getInt32(24,true) !== 2 ||
	    scaleTwoGlyphRecordView.getInt32(28,true) !== 0 || scaleTwoGlyphRecordView.getInt32(48,true) !== 2 ||
	    scaleTwoGlyphRecordView.getInt32(52,true) !== 0 || scaleTwoGlyphRecordView.getInt32(56,true) !== 6 ||
	    scaleTwoGlyphRecordView.getInt32(60,true) !== 4 || uploadedGlyphMasks.byteLength !== 4 ||
	    uploadedGlyphMasks[0] !== 255 || uploadedGlyphMasks[1] !== 128 || uploadedGlyphMasks[2] !== 64 || uploadedGlyphMasks[3] !== 0)
	  throw new Error("canonical scale-two glyph placement or mask reuse mismatch");
	const cpuBeforeScaleTwoShadow = cpuPresents;
	const scaleTwoShadowArgs = Array(23).fill(false);
	scaleTwoShadowArgs[5] = 0;
	scaleTwoShadowArgs[11] = true;
	scaleTwoShadowArgs[17] = 0;
	scaleTwoShadowArgs[22] = 128;
	present(...scaleTwoShadowArgs);
	const scaleTwoShadowVertexView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const scaleTwoShadowRecordView = new DataView(uploadedShadowRecords.buffer,uploadedShadowRecords.byteOffset,uploadedShadowRecords.byteLength);
	if(gpuSubmissions !== 33 || cpuPresents !== cpuBeforeScaleTwoShadow)
	  throw new Error("canonical scale-two radius-eight shadow did not submit through WebGPU");
	if(uploadedVertices.byteLength !== 432 || uploadedDrawCount !== 6 || scaleTwoShadowVertexView.getUint32(56,true) !== 5 ||
	    uploadedShadowRecords.byteLength !== 64 || scaleTwoShadowRecordView.getInt32(0,true) !== 128 ||
	    scaleTwoShadowRecordView.getInt32(4,true) !== 128 || scaleTwoShadowRecordView.getInt32(8,true) !== 256 ||
	    scaleTwoShadowRecordView.getInt32(12,true) !== 256 || scaleTwoShadowRecordView.getInt32(16,true) !== 128 ||
	    scaleTwoShadowRecordView.getInt32(20,true) !== 128 || scaleTwoShadowRecordView.getInt32(24,true) !== 128 ||
	    scaleTwoShadowRecordView.getInt32(28,true) !== 128 || scaleTwoShadowRecordView.getInt32(32,true) !== 0 ||
	    scaleTwoShadowRecordView.getInt32(36,true) !== 0 || scaleTwoShadowRecordView.getInt32(40,true) !== 4 ||
	    scaleTwoShadowRecordView.getInt32(44,true) !== 4 || scaleTwoShadowRecordView.getInt32(48,true) !== -1 ||
	    scaleTwoShadowRecordView.getInt32(52,true) !== 255 || scaleTwoShadowRecordView.getInt32(56,true) !== 8)
	  throw new Error("canonical scale-two shadow record mismatch");
	const cpuBeforeInvalidScaleTwoShadow = cpuPresents;
	const invalidScaleTwoShadowArgs = [...scaleTwoShadowArgs];
	invalidScaleTwoShadowArgs[12] = true;
	present(...invalidScaleTwoShadowArgs);
	if(gpuSubmissions !== 33 || cpuPresents !== cpuBeforeInvalidScaleTwoShadow+1)
	  throw new Error("scale-two device-radius-seventeen shadow did not fail closed to CPU");
	const cpuBeforeScaleTwoShadowRecovery = cpuPresents;
	present(...scaleTwoShadowArgs);
	if(gpuSubmissions !== 34 || cpuPresents !== cpuBeforeScaleTwoShadowRecovery)
	  throw new Error("valid scale-two shadow did not recover WebGPU after radius-seventeen fallback");
	const translatedArgs = Array(24).fill(false);
	translatedArgs[5] = 0;
	translatedArgs[6] = true;
	translatedArgs[17] = 0;
	translatedArgs[22] = 64;
	translatedArgs[23] = 1;
	const cpuBeforeTranslatedFill = cpuPresents;
	present(...translatedArgs);
	const translatedView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	if(gpuSubmissions !== 35 || cpuPresents !== cpuBeforeTranslatedFill || uploadedVertices.byteLength !== 864 || uploadedDrawCount !== 12 ||
	    translatedView.getFloat32(0,true) !== -0.5 || translatedView.getFloat32(4,true) !== 0.5 ||
	    translatedView.getFloat32(144,true) !== 0.5 || translatedView.getFloat32(148,true) !== -1 ||
	    translatedView.getFloat32(288,true) !== 0.5 || translatedView.getFloat32(292,true) !== -1 ||
	    translatedView.getInt32(24,true) !== 64 || translatedView.getInt32(28,true) !== 64 ||
	    translatedView.getInt32(32,true) !== 320 || translatedView.getInt32(36,true) !== 320 ||
	    translatedView.getFloat32(432,true) !== -1 || translatedView.getFloat32(436,true) !== 1 ||
	    translatedView.getInt32(456,true) !== 0 || translatedView.getInt32(460,true) !== 0 ||
	    translatedView.getInt32(464,true) !== 256 || translatedView.getInt32(468,true) !== 256)
	  throw new Error("canonical scoped translation did not reach WebGPU exactly:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeTranslatedFill,bytes:uploadedVertices.byteLength,draw:uploadedDrawCount,
	    p0:[translatedView.getFloat32(0,true),translatedView.getFloat32(4,true)],
	    p2:[translatedView.getFloat32(144,true),translatedView.getFloat32(148,true)],
	    p4:[translatedView.getFloat32(288,true),translatedView.getFloat32(292,true)],
	    bounds:Array.from({length:4},(_,index)=>translatedView.getInt32(24+index*4,true)),
	    restoredBounds:Array.from({length:4},(_,index)=>translatedView.getInt32(456+index*4,true))
	  }));
	const offAxisArgs = translatedArgs.slice();
	offAxisArgs[23] = 2;
	offAxisArgs[6] = false;
	offAxisArgs[11] = true;
	offAxisArgs[25] = 17;
	const cpuBeforeOffAxis = cpuPresents;
	present(...offAxisArgs);
	if(gpuSubmissions !== 35 || cpuPresents !== cpuBeforeOffAxis+1)
	  throw new Error("radius-seventeen shadow inside off-axis scope did not fail closed to CPU");
	const cpuBeforeTranslatedRecovery = cpuPresents;
	present(...translatedArgs);
	if(gpuSubmissions !== 36 || cpuPresents !== cpuBeforeTranslatedRecovery)
	  throw new Error("valid scoped translation did not recover WebGPU after off-axis fallback");
	const translatedPathArgs = translatedArgs.slice();
	translatedPathArgs[6] = false;
	translatedPathArgs[15] = true;
	const cpuBeforeTranslatedPath = cpuPresents;
	present(...translatedPathArgs);
	const translatedPathVertex = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const translatedPathRecord = new DataView(uploadedImageRecords.buffer,uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	if(gpuSubmissions !== 37 || cpuPresents !== cpuBeforeTranslatedPath || uploadedVertices.byteLength !== 432 ||
	    translatedPathVertex.getUint32(56,true) !== 7 || translatedPathVertex.getInt32(24,true) !== 64 ||
	    translatedPathVertex.getInt32(28,true) !== 64 || translatedPathVertex.getInt32(32,true) !== 192 ||
	    translatedPathVertex.getInt32(36,true) !== 192 || uploadedImageRecords.byteLength !== 48 ||
	    translatedPathRecord.getInt32(0,true) !== 64 || translatedPathRecord.getInt32(4,true) !== 64 ||
	    translatedPathRecord.getInt32(8,true) !== 192 || translatedPathRecord.getInt32(12,true) !== 192)
	  throw new Error("canonical PathBlob translation record mismatch");
	const scaleTwoResourceArgs = Array(24).fill(false);
	scaleTwoResourceArgs[5] = 0;
	scaleTwoResourceArgs[17] = 0;
	scaleTwoResourceArgs[22] = 128;
	const cpuBeforeScaleTwoImage = cpuPresents;
	const scaleTwoImageArgs = [...scaleTwoResourceArgs];
	scaleTwoImageArgs[13] = true;
	present(...scaleTwoImageArgs);
	const scaleTwoImageVertexView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const scaleTwoImageRecordView = new DataView(uploadedImageRecords.buffer,uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	if(gpuSubmissions !== 38 || cpuPresents !== cpuBeforeScaleTwoImage || uploadedVertices.byteLength !== 432 ||
	    scaleTwoImageVertexView.getUint32(56,true) !== 6 || uploadedImageRecords.byteLength !== 48 ||
	    scaleTwoImageRecordView.getInt32(0,true) !== 0 || scaleTwoImageRecordView.getInt32(4,true) !== 0 ||
	    scaleTwoImageRecordView.getInt32(8,true) !== 256 || scaleTwoImageRecordView.getInt32(12,true) !== 256 ||
	    scaleTwoImageRecordView.getInt32(16,true) !== 2 || scaleTwoImageRecordView.getInt32(20,true) !== 2 ||
	    uploadedImagePixels.byteLength !== 16)
	  throw new Error("canonical scale-two image did not preserve exact record and source bytes");
	const cpuBeforeScaleTwoPathFill = cpuPresents;
	const scaleTwoPathFillArgs = [...scaleTwoResourceArgs];
	scaleTwoPathFillArgs[15] = true;
	present(...scaleTwoPathFillArgs);
	const scaleTwoPathFillVertexView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const scaleTwoPathFillRecordView = new DataView(uploadedImageRecords.buffer,uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	if(gpuSubmissions !== 39 || cpuPresents !== cpuBeforeScaleTwoPathFill || scaleTwoPathFillVertexView.getUint32(56,true) !== 7 ||
	    scaleTwoPathFillRecordView.getInt32(8,true) !== 256 || scaleTwoPathFillRecordView.getInt32(12,true) !== 256 ||
	    scaleTwoPathFillRecordView.getInt32(24,true) !== 2 || scaleTwoPathFillRecordView.getInt32(28,true) !== 4 ||
	    scaleTwoPathFillRecordView.getInt32(32,true) !== -1 || uploadedImagePixels.byteLength !== 88)
	  throw new Error("canonical scale-two PathBlob fill record mismatch");
	const cpuBeforeScaleTwoPathClip = cpuPresents;
	const scaleTwoPathClipArgs = [...scaleTwoResourceArgs];
	scaleTwoPathClipArgs[18] = true;
	present(...scaleTwoPathClipArgs);
	const scaleTwoPathClipRecordView = new DataView(uploadedClipRecords.buffer,uploadedClipRecords.byteOffset,uploadedClipRecords.byteLength);
	if(gpuSubmissions !== 40 || cpuPresents !== cpuBeforeScaleTwoPathClip || uploadedClipRecords.byteLength !== 32 ||
	    scaleTwoPathClipRecordView.getInt32(8,true) !== 256 || scaleTwoPathClipRecordView.getInt32(12,true) !== 256 ||
	    scaleTwoPathClipRecordView.getInt32(16,true) !== -1 || scaleTwoPathClipRecordView.getInt32(20,true) !== 0)
	  throw new Error("canonical scale-two PathBlob clip record mismatch");
	const cpuBeforeScaleTwoPathStroke = cpuPresents;
	const scaleTwoPathStrokeArgs = [...scaleTwoResourceArgs];
	scaleTwoPathStrokeArgs[19] = true;
	present(...scaleTwoPathStrokeArgs);
	const scaleTwoPathStrokeVertexView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const scaleTwoPathStrokeRecordView = new DataView(uploadedImageRecords.buffer,uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	if(gpuSubmissions !== 41 || cpuPresents !== cpuBeforeScaleTwoPathStroke || scaleTwoPathStrokeVertexView.getUint32(56,true) !== 8 ||
	    scaleTwoPathStrokeRecordView.getInt32(8,true) !== 256 || scaleTwoPathStrokeRecordView.getInt32(12,true) !== 256 ||
	    scaleTwoPathStrokeRecordView.getInt32(40,true) !== 64 || scaleTwoPathStrokeRecordView.getInt32(44,true) !== 3)
	  throw new Error("canonical scale-two PathBlob stroke record mismatch");
	const scaledArgs = translatedArgs.slice();
	scaledArgs[23] = 3;
	const cpuBeforeScaledFill = cpuPresents;
	present(...scaledArgs);
	const scaledView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	if(gpuSubmissions !== 42 || cpuPresents !== cpuBeforeScaledFill || uploadedVertices.byteLength !== 864 || uploadedDrawCount !== 12 ||
	    scaledView.getFloat32(0,true) !== -0.5 || scaledView.getFloat32(4,true) !== 0.5 ||
	    scaledView.getFloat32(144,true) !== 1 || scaledView.getFloat32(148,true) !== -1 ||
	    scaledView.getInt32(24,true) !== 64 || scaledView.getInt32(28,true) !== 64 ||
	    scaledView.getInt32(32,true) !== 576 || scaledView.getInt32(36,true) !== 576 ||
	    scaledView.getInt32(456,true) !== 0 || scaledView.getInt32(460,true) !== 0 ||
	    scaledView.getInt32(464,true) !== 256 || scaledView.getInt32(468,true) !== 256)
	  throw new Error("canonical scoped uniform scale did not reach WebGPU exactly");
	const nonUniformArgs = scaledArgs.slice();
	nonUniformArgs[23] = 4;
	const cpuBeforeNonUniform = cpuPresents;
	present(...nonUniformArgs);
	if(gpuSubmissions !== 42 || cpuPresents !== cpuBeforeNonUniform+1)
	  throw new Error("non-uniform transform did not fail closed to CPU");
	const cpuBeforeScaledRecovery = cpuPresents;
	present(...scaledArgs);
	if(gpuSubmissions !== 43 || cpuPresents !== cpuBeforeScaledRecovery)
	  throw new Error("valid uniform scale did not recover WebGPU after non-uniform fallback");
	const scaledPathStrokeArgs = scaledArgs.slice();
	scaledPathStrokeArgs[6] = false;
	scaledPathStrokeArgs[19] = true;
	const cpuBeforeScaledPathStroke = cpuPresents;
	present(...scaledPathStrokeArgs);
	const scaledPathStrokeRecord = new DataView(uploadedImageRecords.buffer,uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	if(gpuSubmissions !== 44 || cpuPresents !== cpuBeforeScaledPathStroke || uploadedImageRecords.byteLength !== 48 ||
	    scaledPathStrokeRecord.getInt32(0,true) !== 64 || scaledPathStrokeRecord.getInt32(4,true) !== 64 ||
	    scaledPathStrokeRecord.getInt32(8,true) !== 320 || scaledPathStrokeRecord.getInt32(12,true) !== 320 ||
	    scaledPathStrokeRecord.getInt32(40,true) !== 64)
	  throw new Error("canonical uniform-scale PathBlob stroke record mismatch");
	const composedTransformArgs = scaledArgs.slice();
	composedTransformArgs[6] = false;
	composedTransformArgs[23] = 5;
	const cpuBeforeComposedTransform = cpuPresents;
	present(...composedTransformArgs);
	const composedTransformView = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	if(gpuSubmissions !== 45 || cpuPresents !== cpuBeforeComposedTransform || uploadedVertices.byteLength !== 432 ||
	    composedTransformView.getFloat32(0,true) !== 0 || composedTransformView.getFloat32(4,true) !== 0 ||
	    composedTransformView.getFloat32(144,true) !== 1 || composedTransformView.getFloat32(148,true) !== -1 ||
	    composedTransformView.getInt32(24,true) !== 128 || composedTransformView.getInt32(28,true) !== 128 ||
	    composedTransformView.getInt32(32,true) !== 640 || composedTransformView.getInt32(36,true) !== 640)
	  throw new Error("ordered translation-plus-scale composition mismatch");
	const groupArgs = Array(25).fill(false);
	groupArgs[5] = 1;
	groupArgs[6] = true;
	groupArgs[17] = 0;
	groupArgs[22] = 64;
	groupArgs[23] = 0;
	groupArgs[24] = 1;
	const cpuBeforeOpacityGroup = cpuPresents, texturesBeforeOpacityGroup = createdTextures,
	  passesBeforeOpacityGroup = renderPasses.length;
	present(...groupArgs);
	const opacityPasses = renderPasses.slice(passesBeforeOpacityGroup);
	const compositeView = new DataView(uploadedCompositeVertices.buffer,uploadedCompositeVertices.byteOffset,uploadedCompositeVertices.byteLength);
	if(gpuSubmissions !== 46 || cpuPresents !== cpuBeforeOpacityGroup || createdTextures !== texturesBeforeOpacityGroup+1 ||
	    destroyedTextures !== createdTextures || opacityPasses.length !== 2 ||
	    opacityPasses[0].draws.length !== 1 || opacityPasses[0].draws[0].count !== 12 || opacityPasses[0].draws[0].firstVertex !== 0 ||
	    opacityPasses[1].draws.length !== 1 || opacityPasses[1].draws[0].count !== 6 ||
	    uploadedCompositeVertices.byteLength !== 336 || Math.abs(compositeView.getFloat32(16,true)-128/255) > 1e-7 ||
	    compositeView.getUint32(20,true) !== 0 || compositeView.getUint32(24,true) !== 1 ||
	    compositeView.getInt32(28,true) !== 65536 || compositeView.getInt32(40,true) !== 65536 ||
	    compositeView.getUint32(52,true) !== 0 ||
	    !compositePipelineDescriptor || compositePipelineDescriptor.vertex.buffers[0].arrayStride !== 56 ||
	    !uploadedCompositeBindGroup || uploadedCompositeBindGroup.entries.map(entry=>entry.binding).join(",") !== "0,5,6,8" ||
	    !shaderCode.includes("textureLoad(layer_texture, pixel, 0)") || !shaderCode.includes("active_clip_coverage(input.clip_range"))
	  throw new Error("canonical overlapping opacity group did not render offscreen then composite exactly once:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeOpacityGroup,createdTextures,destroyedTextures,
	    compositeBytes:uploadedCompositeVertices.byteLength,opacity:compositeView.getFloat32(16,true),
	    clip:[compositeView.getUint32(20,true),compositeView.getUint32(24,true)],
	    matrix:Array.from({length:4},(_,index)=>compositeView.getInt32(28+index*4,true)),
	    translation:[compositeView.getInt32(44,true),compositeView.getInt32(48,true)],mode:compositeView.getUint32(52,true),
	    stride:compositePipelineDescriptor&&compositePipelineDescriptor.vertex.buffers[0].arrayStride,
	    bindings:uploadedCompositeBindGroup&&uploadedCompositeBindGroup.entries.map(entry=>entry.binding),
	    exactSampleShader:shaderCode.includes("textureLoad(layer_texture, pixel, 0)"),
	    clipShader:shaderCode.includes("active_clip_coverage(input.clip_range"),passDraws:opacityPasses.map(pass=>pass.draws)
	  }));
	const nestedGroupArgs = groupArgs.slice();
	nestedGroupArgs[24] = 2;
	const cpuBeforeNestedGroup = cpuPresents, texturesBeforeNestedGroup = createdTextures,
	  passesBeforeNestedGroup = renderPasses.length;
	present(...nestedGroupArgs);
	const nestedPasses = renderPasses.slice(passesBeforeNestedGroup);
	if(gpuSubmissions !== 47 || cpuPresents !== cpuBeforeNestedGroup || createdTextures !== texturesBeforeNestedGroup+2 ||
	    destroyedTextures !== createdTextures || nestedPasses.length !== 3 ||
	    nestedPasses[0].draws.length !== 1 || nestedPasses[0].draws[0].count !== 12 ||
	    nestedPasses[1].draws.length !== 1 || nestedPasses[1].draws[0].count !== 6 ||
	    nestedPasses[2].draws.length !== 1 || nestedPasses[2].draws[0].count !== 6)
	  throw new Error("canonical nested opacity groups did not composite innermost-first:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,createdTextures,destroyedTextures,passDraws:nestedPasses.map(pass=>pass.draws)
	  }));
	const excessiveGroupArgs = groupArgs.slice();
	excessiveGroupArgs[24] = 9;
	const cpuBeforeExcessiveGroup = cpuPresents;
	present(...excessiveGroupArgs);
	if(gpuSubmissions !== 47 || cpuPresents !== cpuBeforeExcessiveGroup+1)
	  throw new Error("ninth active opacity group did not fail closed to CPU");
	const cpuBeforeOpacityRecovery = cpuPresents;
	present(...groupArgs);
	if(gpuSubmissions !== 48 || cpuPresents !== cpuBeforeOpacityRecovery || destroyedTextures !== createdTextures)
	  throw new Error("valid opacity group did not recover WebGPU after depth overflow");
	const radiusSixteenArgs = Array(26).fill(false);
	radiusSixteenArgs[5] = 0;
	radiusSixteenArgs[11] = true;
	radiusSixteenArgs[17] = 0;
	radiusSixteenArgs[22] = 64;
	radiusSixteenArgs[23] = 0;
	radiusSixteenArgs[24] = 0;
	radiusSixteenArgs[25] = 16;
	const cpuBeforeRadiusSixteen = cpuPresents;
	present(...radiusSixteenArgs);
	const radiusSixteenRecord = new DataView(uploadedShadowRecords.buffer,uploadedShadowRecords.byteOffset,uploadedShadowRecords.byteLength);
	if(gpuSubmissions !== 49 || cpuPresents !== cpuBeforeRadiusSixteen || radiusSixteenRecord.getInt32(56,true) !== 16 ||
	    !shaderCode.includes("var delta_y = -16") || !shaderCode.includes("if (delta_y > 16)"))
	  throw new Error("canonical device-radius-sixteen shadow did not submit through WebGPU");
	const scaleTwoRadiusSixteenArgs = radiusSixteenArgs.slice();
	scaleTwoRadiusSixteenArgs[22] = 128;
	const cpuBeforeScaleTwoRadiusSixteen = cpuPresents;
	present(...scaleTwoRadiusSixteenArgs);
	const scaleTwoRadiusSixteenRecord = new DataView(uploadedShadowRecords.buffer,uploadedShadowRecords.byteOffset,uploadedShadowRecords.byteLength);
	if(gpuSubmissions !== 50 || cpuPresents !== cpuBeforeScaleTwoRadiusSixteen || scaleTwoRadiusSixteenRecord.getInt32(56,true) !== 16)
	  throw new Error("canonical scale-two device-radius-sixteen shadow did not submit through WebGPU");
	const pairedRadiusSixteenArgs = radiusSixteenArgs.slice();
	pairedRadiusSixteenArgs[6] = true;
	const cpuBeforePairedRadiusSixteen = cpuPresents;
	present(...pairedRadiusSixteenArgs);
	const pairedRadiusSixteenRecord = new DataView(uploadedShadowRecords.buffer,uploadedShadowRecords.byteOffset,uploadedShadowRecords.byteLength);
	if(gpuSubmissions !== 51 || cpuPresents !== cpuBeforePairedRadiusSixteen || uploadedDrawCount !== 12 ||
	    uploadedShadowRecords.byteLength !== 128 || pairedRadiusSixteenRecord.getInt32(56,true) !== 16 ||
	    pairedRadiusSixteenRecord.getInt32(120,true) !== 16)
	  throw new Error("two ordered device-radius-sixteen shadows did not submit through WebGPU");
	const radiusSeventeenArgs = radiusSixteenArgs.slice();
	radiusSeventeenArgs[25] = 17;
	const cpuBeforeRadiusSeventeen = cpuPresents;
	present(...radiusSeventeenArgs);
	if(gpuSubmissions !== 51 || cpuPresents !== cpuBeforeRadiusSeventeen+1)
	  throw new Error("device-radius-seventeen shadow did not fail closed to CPU");
	const cpuBeforeRadiusSixteenRecovery = cpuPresents;
	present(...radiusSixteenArgs);
	if(gpuSubmissions !== 52 || cpuPresents !== cpuBeforeRadiusSixteenRecovery)
	  throw new Error("valid radius-sixteen shadow did not recover WebGPU after radius-seventeen fallback");
	const cpuBeforeSubmissionFailure = cpuPresents, buffersBeforeSubmissionFailure = createdBuffers,
	  texturesBeforeSubmissionFailure = createdTextures;
	failCommandEncoder = true;
	present(...groupArgs);
	failCommandEncoder = false;
	if(gpuSubmissions !== 52 || cpuPresents !== cpuBeforeSubmissionFailure+1 ||
	    createdBuffers !== buffersBeforeSubmissionFailure+9 || destroyedBuffers !== createdBuffers ||
	    createdTextures !== texturesBeforeSubmissionFailure+1 || destroyedTextures !== createdTextures)
	  throw new Error("failed WebGPU submission did not release all transient buffers before CPU fallback:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeSubmissionFailure,buffersBeforeSubmissionFailure,createdBuffers,destroyedBuffers,
	    texturesBeforeSubmissionFailure,createdTextures,destroyedTextures
	  }));
	const cpuBeforeSubmissionRecovery = cpuPresents;
	present(...groupArgs);
	if(gpuSubmissions !== 53 || cpuPresents !== cpuBeforeSubmissionRecovery || destroyedBuffers !== createdBuffers)
	  throw new Error("valid frame did not recover WebGPU after controlled submission failure");
	const affineImageArgs = Array(26).fill(false);
	affineImageArgs[13] = true;
	affineImageArgs[17] = 0;
	affineImageArgs[22] = 64;
	affineImageArgs[23] = 2;
	const cpuBeforeAffineImage = cpuPresents, texturesBeforeAffineImage = createdTextures,
	  passesBeforeAffineImage = renderPasses.length;
	present(...affineImageArgs);
	const affineImagePasses = renderPasses.slice(passesBeforeAffineImage);
	const affineCompositeView = new DataView(uploadedCompositeVertices.buffer,
	  uploadedCompositeVertices.byteOffset,uploadedCompositeVertices.byteLength);
	if(gpuSubmissions !== 54 || cpuPresents !== cpuBeforeAffineImage || createdTextures !== texturesBeforeAffineImage+1 ||
	    destroyedTextures !== createdTextures || affineImagePasses.length !== 2 ||
	    affineImagePasses[0].draws.length !== 1 || affineImagePasses[0].draws[0].count !== 6 ||
	    affineImagePasses[1].draws.length !== 1 || affineImagePasses[1].draws[0].count !== 6 ||
	    uploadedCompositeVertices.byteLength !== 336 || affineCompositeView.getFloat32(16,true) !== 1 ||
	    affineCompositeView.getInt32(28,true) !== 65536 || affineCompositeView.getInt32(32,true) !== 65536 ||
	    affineCompositeView.getInt32(36,true) !== 0 || affineCompositeView.getInt32(40,true) !== 65536 ||
	    affineCompositeView.getInt32(44,true) !== 64 || affineCompositeView.getInt32(48,true) !== 64 ||
	    affineCompositeView.getUint32(52,true) !== 1 || !shaderCode.includes("affine_inverse_coordinate") ||
	    !shaderCode.includes("textureLoad(layer_texture, source, 0)") ||
	    !shaderCode.includes("(sum + vec4i(8, 8, 8, 8))"))
	  throw new Error("canonical saved arbitrary-affine image did not render offscreen then resolve once:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineImage,createdTextures,destroyedTextures,
	    passDraws:affineImagePasses.map(pass=>pass.draws)
	  }));
	const affineBlurFallbackArgs = affineImageArgs.slice();
	affineBlurFallbackArgs[11] = true;
	affineBlurFallbackArgs[13] = false;
	affineBlurFallbackArgs[25] = 17;
	const cpuBeforeAffineBlurFallback = cpuPresents;
	present(...affineBlurFallbackArgs);
	if(gpuSubmissions !== 54 || cpuPresents !== cpuBeforeAffineBlurFallback+1)
	  throw new Error("radius-seventeen shadow inside bounded affine scope did not fail closed to CPU:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineBlurFallback
	  }));
	const affineOpacityArgs = affineImageArgs.slice();
	affineOpacityArgs[24] = 1;
	const cpuBeforeAffineOpacity = cpuPresents;
	present(...affineOpacityArgs);
	if(gpuSubmissions !== 54 || cpuPresents !== cpuBeforeAffineOpacity+1)
	  throw new Error("opacity layer around bounded affine image did not fail closed to CPU");
	const duplicateAffineImageArgs = affineImageArgs.slice();
	duplicateAffineImageArgs[26] = true;
	const cpuBeforeDuplicateAffineImage = cpuPresents, texturesBeforeDuplicateAffineImage = createdTextures,
	  passesBeforeDuplicateAffineImage = renderPasses.length;
	present(...duplicateAffineImageArgs);
	const duplicateAffineImagePasses = renderPasses.slice(passesBeforeDuplicateAffineImage);
	const duplicateAffineImageRecords = new DataView(uploadedImageRecords.buffer,
	  uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	if(gpuSubmissions !== 55 || cpuPresents !== cpuBeforeDuplicateAffineImage ||
	    createdTextures !== texturesBeforeDuplicateAffineImage+1 || destroyedTextures !== createdTextures ||
	    duplicateAffineImagePasses.length !== 2 || duplicateAffineImagePasses[0].draws.length !== 1 ||
	    duplicateAffineImagePasses[0].draws[0].count !== 12 || duplicateAffineImagePasses[1].draws.length !== 1 ||
	    duplicateAffineImagePasses[1].draws[0].count !== 6 || uploadedImageRecords.byteLength !== 96 ||
	    duplicateAffineImageRecords.getInt32(48,true) !== 64 || duplicateAffineImageRecords.getInt32(52,true) !== 0 ||
	    duplicateAffineImageRecords.getInt32(56,true) !== 320 || duplicateAffineImageRecords.getInt32(60,true) !== 256)
	  throw new Error("two ordered images inside one affine layer did not resolve exactly once:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeDuplicateAffineImage,createdTextures,destroyedTextures,
	    imageBytes:uploadedImageRecords.byteLength,passDraws:duplicateAffineImagePasses.map(pass=>pass.draws)
	  }));
	const excessiveAffineImagesArgs = affineImageArgs.slice();
	excessiveAffineImagesArgs[26] = 8;
	const cpuBeforeExcessiveAffineImages = cpuPresents;
	present(...excessiveAffineImagesArgs);
	if(gpuSubmissions !== 55 || cpuPresents !== cpuBeforeExcessiveAffineImages+1)
	  throw new Error("ninth image inside bounded affine layer did not fail closed to CPU");
	const overflowingAffineImageArgs = affineImageArgs.slice();
	overflowingAffineImageArgs[23] = 6;
	const cpuBeforeOverflowingAffineImage = cpuPresents;
	present(...overflowingAffineImageArgs);
	if(gpuSubmissions !== 55 || cpuPresents !== cpuBeforeOverflowingAffineImage+1)
	  throw new Error("overflow-risk affine inverse did not fail closed to CPU");
	const cpuBeforeAffineImageRecovery = cpuPresents;
	present(...affineImageArgs);
	if(gpuSubmissions !== 56 || cpuPresents !== cpuBeforeAffineImageRecovery || destroyedTextures !== createdTextures)
	  throw new Error("valid affine image did not recover WebGPU after bounded-scope fallbacks");
	const affineGlyphArgs = Array(27).fill(false);
	affineGlyphArgs[9] = true;
	affineGlyphArgs[17] = 0;
	affineGlyphArgs[22] = 64;
	affineGlyphArgs[23] = 2;
	const cpuBeforeAffineGlyph = cpuPresents, texturesBeforeAffineGlyph = createdTextures,
	  passesBeforeAffineGlyph = renderPasses.length;
	present(...affineGlyphArgs);
	const affineGlyphPasses = renderPasses.slice(passesBeforeAffineGlyph);
	if(gpuSubmissions !== 57 || cpuPresents !== cpuBeforeAffineGlyph || createdTextures !== texturesBeforeAffineGlyph+1 ||
	    destroyedTextures !== createdTextures || affineGlyphPasses.length !== 2 ||
	    affineGlyphPasses[0].draws.length !== 1 || affineGlyphPasses[0].draws[0].count !== 12 ||
	    affineGlyphPasses[1].draws.length !== 1 || affineGlyphPasses[1].draws[0].count !== 6 ||
	    uploadedGlyphRecords.byteLength !== 96 || uploadedGlyphMasks.byteLength !== 4)
	  throw new Error("canonical generation-bound glyph run did not render inside one affine layer:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineGlyph,createdTextures,destroyedTextures,
	    glyphBytes:uploadedGlyphRecords.byteLength,maskBytes:uploadedGlyphMasks.byteLength,
	    passDraws:affineGlyphPasses.map(pass=>pass.draws)
	  }));
	const duplicateAffineGlyphArgs = affineGlyphArgs.slice();
	duplicateAffineGlyphArgs[26] = true;
	const cpuBeforeDuplicateAffineGlyph = cpuPresents, texturesBeforeDuplicateAffineGlyph = createdTextures,
	  passesBeforeDuplicateAffineGlyph = renderPasses.length;
	present(...duplicateAffineGlyphArgs);
	const duplicateAffineGlyphPasses = renderPasses.slice(passesBeforeDuplicateAffineGlyph);
	if(gpuSubmissions !== 58 || cpuPresents !== cpuBeforeDuplicateAffineGlyph ||
	    createdTextures !== texturesBeforeDuplicateAffineGlyph+1 || destroyedTextures !== createdTextures ||
	    duplicateAffineGlyphPasses.length !== 2 || duplicateAffineGlyphPasses[0].draws.length !== 1 ||
	    duplicateAffineGlyphPasses[0].draws[0].count !== 24 || duplicateAffineGlyphPasses[1].draws.length !== 1 ||
	    duplicateAffineGlyphPasses[1].draws[0].count !== 6 || uploadedGlyphRecords.byteLength !== 192 ||
	    uploadedGlyphMasks.byteLength !== 4)
	  throw new Error("two ordered glyph runs inside one affine layer did not resolve exactly once:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeDuplicateAffineGlyph,createdTextures,destroyedTextures,
	    glyphBytes:uploadedGlyphRecords.byteLength,maskBytes:uploadedGlyphMasks.byteLength,
	    passDraws:duplicateAffineGlyphPasses.map(pass=>pass.draws)
	  }));
	const excessiveAffineGlyphsArgs = affineGlyphArgs.slice();
	excessiveAffineGlyphsArgs[26] = 8;
	const cpuBeforeExcessiveAffineGlyphs = cpuPresents;
	present(...excessiveAffineGlyphsArgs);
	if(gpuSubmissions !== 58 || cpuPresents !== cpuBeforeExcessiveAffineGlyphs+1)
	  throw new Error("ninth glyph run inside bounded affine layer did not fail closed to CPU");
	const cpuBeforeAffineGlyphRecovery = cpuPresents;
	present(...affineGlyphArgs);
	if(gpuSubmissions !== 59 || cpuPresents !== cpuBeforeAffineGlyphRecovery || destroyedTextures !== createdTextures)
	  throw new Error("valid affine glyph run did not recover WebGPU after bounded-scope fallback");
	const mixedAffineResourceArgs = Array(28).fill(false);
	mixedAffineResourceArgs[17] = 0;
	mixedAffineResourceArgs[22] = 64;
	mixedAffineResourceArgs[23] = 2;
	mixedAffineResourceArgs[27] = true;
	const cpuBeforeMixedAffineResources = cpuPresents, texturesBeforeMixedAffineResources = createdTextures,
	  passesBeforeMixedAffineResources = renderPasses.length;
	present(...mixedAffineResourceArgs);
	const mixedAffineResourcePasses = renderPasses.slice(passesBeforeMixedAffineResources);
	if(gpuSubmissions !== 60 || cpuPresents !== cpuBeforeMixedAffineResources ||
	    createdTextures !== texturesBeforeMixedAffineResources+1 || destroyedTextures !== createdTextures ||
	    mixedAffineResourcePasses.length !== 2 || mixedAffineResourcePasses[0].draws.length !== 1 ||
	    mixedAffineResourcePasses[0].draws[0].count !== 18 || mixedAffineResourcePasses[1].draws.length !== 1 ||
	    mixedAffineResourcePasses[1].draws[0].count !== 6 || uploadedImageRecords.byteLength !== 48 ||
	    uploadedGlyphRecords.byteLength !== 96 || uploadedGlyphMasks.byteLength !== 4 || uploadedImagePixels.byteLength !== 16)
	  throw new Error("ordered image plus glyph run did not share one affine source pass and resolve:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeMixedAffineResources,createdTextures,destroyedTextures,
	    imageBytes:uploadedImageRecords.byteLength,glyphBytes:uploadedGlyphRecords.byteLength,
	    maskBytes:uploadedGlyphMasks.byteLength,pixelBytes:uploadedImagePixels.byteLength,
	    passDraws:mixedAffineResourcePasses.map(pass=>pass.draws)
	  }));
	const affinePathArgs = Array(28).fill(false);
	affinePathArgs[15] = true;
	affinePathArgs[17] = 0;
	affinePathArgs[22] = 64;
	affinePathArgs[23] = 2;
	const cpuBeforeAffinePath = cpuPresents, texturesBeforeAffinePath = createdTextures,
	  passesBeforeAffinePath = renderPasses.length;
	present(...affinePathArgs);
	const affinePathPasses = renderPasses.slice(passesBeforeAffinePath);
	if(gpuSubmissions !== 61 || cpuPresents !== cpuBeforeAffinePath ||
	    createdTextures !== texturesBeforeAffinePath+1 || destroyedTextures !== createdTextures ||
	    affinePathPasses.length !== 2 || affinePathPasses[0].draws.length !== 1 ||
	    affinePathPasses[0].draws[0].count !== 6 || affinePathPasses[1].draws.length !== 1 ||
	    affinePathPasses[1].draws[0].count !== 6 || uploadedImageRecords.byteLength !== 48 ||
	    uploadedImagePixels.byteLength !== 88)
	  throw new Error("generation-bound TPB1 fill did not render inside one affine layer:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffinePath,createdTextures,destroyedTextures,
	    pathRecordBytes:uploadedImageRecords.byteLength,pathBytes:uploadedImagePixels.byteLength,
	    passDraws:affinePathPasses.map(pass=>pass.draws)
	  }));
	const affinePathStrokeArgs = Array(28).fill(false);
	affinePathStrokeArgs[17] = 0;
	affinePathStrokeArgs[19] = true;
	affinePathStrokeArgs[22] = 64;
	affinePathStrokeArgs[23] = 2;
	const cpuBeforeAffinePathStroke = cpuPresents, texturesBeforeAffinePathStroke = createdTextures,
	  passesBeforeAffinePathStroke = renderPasses.length;
	present(...affinePathStrokeArgs);
	const affinePathStrokePasses = renderPasses.slice(passesBeforeAffinePathStroke);
	if(gpuSubmissions !== 62 || cpuPresents !== cpuBeforeAffinePathStroke ||
	    createdTextures !== texturesBeforeAffinePathStroke+1 || destroyedTextures !== createdTextures ||
	    affinePathStrokePasses.length !== 2 || affinePathStrokePasses[0].draws.length !== 1 ||
	    affinePathStrokePasses[0].draws[0].count !== 6 || affinePathStrokePasses[1].draws.length !== 1 ||
	    affinePathStrokePasses[1].draws[0].count !== 6 || uploadedImageRecords.byteLength !== 48 ||
	    uploadedImagePixels.byteLength !== 88)
	  throw new Error("generation-bound TPB1 stroke did not render inside one affine layer:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffinePathStroke,createdTextures,destroyedTextures,
	    pathRecordBytes:uploadedImageRecords.byteLength,pathBytes:uploadedImagePixels.byteLength,
	    passDraws:affinePathStrokePasses.map(pass=>pass.draws)
	  }));
	const excessiveAffinePathsArgs = affinePathArgs.slice();
	excessiveAffinePathsArgs[26] = 8;
	const cpuBeforeExcessiveAffinePaths = cpuPresents;
	present(...excessiveAffinePathsArgs);
	if(gpuSubmissions !== 62 || cpuPresents !== cpuBeforeExcessiveAffinePaths+1)
	  throw new Error("ninth TPB1 fill inside bounded affine layer did not fail closed to CPU");
	const cpuBeforeAffinePathRecovery = cpuPresents;
	present(...affinePathArgs);
	if(gpuSubmissions !== 63 || cpuPresents !== cpuBeforeAffinePathRecovery || destroyedTextures !== createdTextures)
	  throw new Error("valid affine TPB1 fill did not recover WebGPU after bounded-scope fallback");
	const affineFillArgs = Array(28).fill(false);
	affineFillArgs[17] = 0;
	affineFillArgs[22] = 64;
	affineFillArgs[23] = 2;
	const cpuBeforeAffineFill = cpuPresents, texturesBeforeAffineFill = createdTextures,
	  passesBeforeAffineFill = renderPasses.length;
	present(...affineFillArgs);
	const affineFillPasses = renderPasses.slice(passesBeforeAffineFill);
	if(gpuSubmissions !== 64 || cpuPresents !== cpuBeforeAffineFill ||
	    createdTextures !== texturesBeforeAffineFill+1 || destroyedTextures !== createdTextures ||
	    affineFillPasses.length !== 2 || affineFillPasses[0].draws.length !== 1 ||
	    affineFillPasses[0].draws[0].count !== 6 || affineFillPasses[1].draws.length !== 1 ||
	    affineFillPasses[1].draws[0].count !== 6 || uploadedVertices.byteLength !== 432)
	  throw new Error("canonical rect fill did not render inside one affine layer:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineFill,createdTextures,destroyedTextures,
	    vertexBytes:uploadedVertices.byteLength,passDraws:affineFillPasses.map(pass=>pass.draws)
	  }));
	const affineRoundedFillArgs = affineFillArgs.slice();
	affineRoundedFillArgs[1] = true;
	const cpuBeforeAffineRoundedFill = cpuPresents, texturesBeforeAffineRoundedFill = createdTextures,
	  passesBeforeAffineRoundedFill = renderPasses.length;
	present(...affineRoundedFillArgs);
	const affineRoundedFillPasses = renderPasses.slice(passesBeforeAffineRoundedFill);
	const affineRoundedFillVertex = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	if(gpuSubmissions !== 65 || cpuPresents !== cpuBeforeAffineRoundedFill ||
	    createdTextures !== texturesBeforeAffineRoundedFill+1 || destroyedTextures !== createdTextures ||
	    affineRoundedFillPasses.length !== 2 || affineRoundedFillPasses[0].draws.length !== 1 ||
	    affineRoundedFillPasses[0].draws[0].count !== 6 || affineRoundedFillPasses[1].draws.length !== 1 ||
	    affineRoundedFillPasses[1].draws[0].count !== 6 || uploadedVertices.byteLength !== 432 ||
	    affineRoundedFillVertex.getUint32(56,true) !== 1 || affineRoundedFillVertex.getInt32(40,true) !== 64)
	  throw new Error("canonical rounded fill did not render inside one affine layer:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineRoundedFill,createdTextures,destroyedTextures,
	    kind:affineRoundedFillVertex.getUint32(56,true),radius:affineRoundedFillVertex.getInt32(40,true),
	    passDraws:affineRoundedFillPasses.map(pass=>pass.draws)
	  }));
	const affineGradientArgs = affineFillArgs.slice();
	affineGradientArgs[7] = true;
	const cpuBeforeAffineGradient = cpuPresents, texturesBeforeAffineGradient = createdTextures,
	  passesBeforeAffineGradient = renderPasses.length;
	present(...affineGradientArgs);
	const affineGradientPasses = renderPasses.slice(passesBeforeAffineGradient);
	const affineGradientVertex = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	if(gpuSubmissions !== 66 || cpuPresents !== cpuBeforeAffineGradient ||
	    createdTextures !== texturesBeforeAffineGradient+1 || destroyedTextures !== createdTextures ||
	    affineGradientPasses.length !== 2 || affineGradientPasses[0].draws.length !== 1 ||
	    affineGradientPasses[0].draws[0].count !== 6 || affineGradientPasses[1].draws.length !== 1 ||
	    affineGradientPasses[1].draws[0].count !== 6 || affineGradientVertex.getUint32(56,true) !== 3 ||
	    uploadedGradientRecords.byteLength !== 48)
	  throw new Error("canonical gradient did not render inside one affine layer:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineGradient,createdTextures,destroyedTextures,
	    kind:affineGradientVertex.getUint32(56,true),gradientBytes:uploadedGradientRecords.byteLength,
	    passDraws:affineGradientPasses.map(pass=>pass.draws)
	  }));
	const affineBorderArgs = affineFillArgs.slice();
	affineBorderArgs[3] = true;
	const cpuBeforeAffineBorder = cpuPresents, texturesBeforeAffineBorder = createdTextures,
	  passesBeforeAffineBorder = renderPasses.length;
	present(...affineBorderArgs);
	const affineBorderPasses = renderPasses.slice(passesBeforeAffineBorder);
	const affineBorderVertex = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	if(gpuSubmissions !== 67 || cpuPresents !== cpuBeforeAffineBorder ||
	    createdTextures !== texturesBeforeAffineBorder+1 || destroyedTextures !== createdTextures ||
	    affineBorderPasses.length !== 2 || affineBorderPasses[0].draws.length !== 1 ||
	    affineBorderPasses[0].draws[0].count !== 6 || affineBorderPasses[1].draws.length !== 1 ||
	    affineBorderPasses[1].draws[0].count !== 6 || affineBorderVertex.getUint32(56,true) !== 2 ||
	    affineBorderVertex.getInt32(60,true) !== 64)
	  throw new Error("canonical border did not render inside one affine layer:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineBorder,createdTextures,destroyedTextures,
	    kind:affineBorderVertex.getUint32(56,true),width:affineBorderVertex.getInt32(60,true),
	    passDraws:affineBorderPasses.map(pass=>pass.draws)
	  }));
	const affineZeroBlurShadowArgs = affineFillArgs.slice();
	affineZeroBlurShadowArgs[11] = true;
	affineZeroBlurShadowArgs[22] = 128;
	affineZeroBlurShadowArgs[25] = -1;
	const cpuBeforeAffineZeroBlurShadow = cpuPresents, texturesBeforeAffineZeroBlurShadow = createdTextures,
	  passesBeforeAffineZeroBlurShadow = renderPasses.length;
	present(...affineZeroBlurShadowArgs);
	const affineZeroBlurShadowPasses = renderPasses.slice(passesBeforeAffineZeroBlurShadow);
	const affineZeroBlurShadowVertex = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const affineZeroBlurShadowRecord = new DataView(uploadedShadowRecords.buffer,uploadedShadowRecords.byteOffset,uploadedShadowRecords.byteLength);
	if(gpuSubmissions !== 68 || cpuPresents !== cpuBeforeAffineZeroBlurShadow ||
	    createdTextures !== texturesBeforeAffineZeroBlurShadow+1 || destroyedTextures !== createdTextures ||
	    affineZeroBlurShadowPasses.length !== 2 || affineZeroBlurShadowPasses[0].draws.length !== 1 ||
	    affineZeroBlurShadowPasses[0].draws[0].count !== 6 || affineZeroBlurShadowPasses[1].draws.length !== 1 ||
	    affineZeroBlurShadowPasses[1].draws[0].count !== 6 || affineZeroBlurShadowVertex.getUint32(56,true) !== 5 ||
	    uploadedShadowRecords.byteLength !== 64 || affineZeroBlurShadowRecord.getInt32(56,true) !== 0)
	  throw new Error("canonical zero-blur shadow did not render inside one affine layer:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineZeroBlurShadow,createdTextures,destroyedTextures,
	    kind:affineZeroBlurShadowVertex.getUint32(56,true),blur:affineZeroBlurShadowRecord.getInt32(56,true),
	    passDraws:affineZeroBlurShadowPasses.map(pass=>pass.draws),states:states.slice(-3)
	  }));
	const excessiveAffineFillsArgs = affineFillArgs.slice();
	excessiveAffineFillsArgs[26] = 8;
	const cpuBeforeExcessiveAffineFills = cpuPresents;
	present(...excessiveAffineFillsArgs);
	if(gpuSubmissions !== 68 || cpuPresents !== cpuBeforeExcessiveAffineFills+1)
	  throw new Error("ninth rect fill inside bounded affine layer did not fail closed to CPU");
	const cpuBeforeAffineFillRecovery = cpuPresents;
	present(...affineFillArgs);
	if(gpuSubmissions !== 69 || cpuPresents !== cpuBeforeAffineFillRecovery || destroyedTextures !== createdTextures)
	  throw new Error("valid affine rect fill did not recover WebGPU after bounded-scope fallback");
	const affineRoundedClipArgs = affineFillArgs.slice();
	affineRoundedClipArgs[5] = 1;
	const cpuBeforeAffineRoundedClip = cpuPresents, texturesBeforeAffineRoundedClip = createdTextures,
	  passesBeforeAffineRoundedClip = renderPasses.length;
	present(...affineRoundedClipArgs);
	const affineRoundedClipPasses = renderPasses.slice(passesBeforeAffineRoundedClip);
	const affineRoundedClipVertex = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	if(gpuSubmissions !== 70 || cpuPresents !== cpuBeforeAffineRoundedClip ||
	    createdTextures !== texturesBeforeAffineRoundedClip+1 || destroyedTextures !== createdTextures ||
	    affineRoundedClipPasses.length !== 2 || affineRoundedClipPasses[0].draws.length !== 1 ||
	    affineRoundedClipPasses[0].draws[0].count !== 6 || affineRoundedClipPasses[1].draws.length !== 1 ||
	    affineRoundedClipPasses[1].draws[0].count !== 6 || uploadedClipRecords.byteLength !== 32 ||
	    affineRoundedClipVertex.getUint32(64,true) !== 0 || affineRoundedClipVertex.getUint32(68,true) !== 1)
	  throw new Error("rounded clip did not constrain one affine source pass and resolve:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineRoundedClip,createdTextures,destroyedTextures,
	    clipBytes:uploadedClipRecords.byteLength,
	    clip:[affineRoundedClipVertex.getUint32(64,true),affineRoundedClipVertex.getUint32(68,true)],
	    passDraws:affineRoundedClipPasses.map(pass=>pass.draws)
	  }));
	const affinePathClipArgs = affineFillArgs.slice();
	affinePathClipArgs[18] = true;
	const cpuBeforeAffinePathClip = cpuPresents, texturesBeforeAffinePathClip = createdTextures,
	  passesBeforeAffinePathClip = renderPasses.length;
	present(...affinePathClipArgs);
	const affinePathClipPasses = renderPasses.slice(passesBeforeAffinePathClip);
	const affinePathClipVertex = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	if(gpuSubmissions !== 71 || cpuPresents !== cpuBeforeAffinePathClip ||
	    createdTextures !== texturesBeforeAffinePathClip+1 || destroyedTextures !== createdTextures ||
	    affinePathClipPasses.length !== 2 || affinePathClipPasses[0].draws.length !== 1 ||
	    affinePathClipPasses[0].draws[0].count !== 6 || affinePathClipPasses[1].draws.length !== 1 ||
	    affinePathClipPasses[1].draws[0].count !== 6 || uploadedClipRecords.byteLength !== 32 ||
	    uploadedImageRecords.byteLength !== 48 || uploadedImagePixels.byteLength !== 88 ||
	    affinePathClipVertex.getUint32(64,true) !== 0 || affinePathClipVertex.getUint32(68,true) !== 1)
	  throw new Error("TPB1 clip did not constrain one affine source pass and resolve:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffinePathClip,createdTextures,destroyedTextures,
	    clipBytes:uploadedClipRecords.byteLength,pathRecordBytes:uploadedImageRecords.byteLength,
	    pathBytes:uploadedImagePixels.byteLength,
	    clip:[affinePathClipVertex.getUint32(64,true),affinePathClipVertex.getUint32(68,true)],
	    passDraws:affinePathClipPasses.map(pass=>pass.draws)
	  }));
	const affineInnerOpacityArgs = Array(29).fill(false);
	affineInnerOpacityArgs[17] = 0;
	affineInnerOpacityArgs[22] = 64;
	affineInnerOpacityArgs[23] = 2;
	affineInnerOpacityArgs[28] = true;
	const cpuBeforeAffineInnerOpacity = cpuPresents, texturesBeforeAffineInnerOpacity = createdTextures,
	  passesBeforeAffineInnerOpacity = renderPasses.length;
	present(...affineInnerOpacityArgs);
	const affineInnerOpacityPasses = renderPasses.slice(passesBeforeAffineInnerOpacity);
	const affineInnerOpacityComposites = new DataView(uploadedCompositeVertices.buffer,
	  uploadedCompositeVertices.byteOffset,uploadedCompositeVertices.byteLength);
	const affineMode = uploadedCompositeVertices.byteLength >= 336 ? affineInnerOpacityComposites.getUint32(52,true) : -1;
	const innerOpacity = uploadedCompositeVertices.byteLength >= 672 ? affineInnerOpacityComposites.getFloat32(352,true) : -1;
	const innerMode = uploadedCompositeVertices.byteLength >= 672 ? affineInnerOpacityComposites.getUint32(388,true) : -1;
	if(gpuSubmissions !== 72 || cpuPresents !== cpuBeforeAffineInnerOpacity ||
	    createdTextures !== texturesBeforeAffineInnerOpacity+2 || destroyedTextures !== createdTextures ||
	    affineInnerOpacityPasses.length !== 3 || affineInnerOpacityPasses.some(pass=>pass.draws.length !== 1) ||
	    affineInnerOpacityPasses.some(pass=>pass.draws[0].count !== 6) || uploadedCompositeVertices.byteLength !== 672 ||
	    affineMode !== 1 || Math.abs(innerOpacity-128/255) > 1e-7 || innerMode !== 0)
	  throw new Error("inner opacity did not composite into the affine source before one resolve:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineInnerOpacity,createdTextures,destroyedTextures,
	    compositeBytes:uploadedCompositeVertices.byteLength,
	    modes:[affineMode,innerMode],opacity:innerOpacity,
	    passDraws:affineInnerOpacityPasses.map(pass=>pass.draws)
	  }));
	const nestedAffineInnerOpacityArgs = affineInnerOpacityArgs.slice();
	nestedAffineInnerOpacityArgs[24] = 2;
	const cpuBeforeNestedAffineInnerOpacity = cpuPresents, texturesBeforeNestedAffineInnerOpacity = createdTextures,
	  passesBeforeNestedAffineInnerOpacity = renderPasses.length;
	present(...nestedAffineInnerOpacityArgs);
	const nestedAffineInnerOpacityPasses = renderPasses.slice(passesBeforeNestedAffineInnerOpacity);
	const nestedAffineInnerOpacityComposites = new DataView(uploadedCompositeVertices.buffer,
	  uploadedCompositeVertices.byteOffset,uploadedCompositeVertices.byteLength);
	if(gpuSubmissions !== 73 || cpuPresents !== cpuBeforeNestedAffineInnerOpacity ||
	    createdTextures !== texturesBeforeNestedAffineInnerOpacity+3 || destroyedTextures !== createdTextures ||
	    nestedAffineInnerOpacityPasses.length !== 4 || nestedAffineInnerOpacityPasses.some(pass=>pass.draws.length !== 1) ||
	    nestedAffineInnerOpacityPasses.some(pass=>pass.draws[0].count !== 6) || uploadedCompositeVertices.byteLength !== 1008 ||
	    nestedAffineInnerOpacityComposites.getUint32(52,true) !== 1 ||
	    nestedAffineInnerOpacityComposites.getUint32(388,true) !== 0 ||
	    nestedAffineInnerOpacityComposites.getUint32(724,true) !== 0)
	  throw new Error("nested inner opacity did not composite innermost-first before affine resolve");
	const excessiveAffineInnerOpacityArgs = affineInnerOpacityArgs.slice();
	excessiveAffineInnerOpacityArgs[24] = 8;
	const cpuBeforeExcessiveAffineInnerOpacity = cpuPresents;
	present(...excessiveAffineInnerOpacityArgs);
	if(gpuSubmissions !== 73 || cpuPresents !== cpuBeforeExcessiveAffineInnerOpacity+1)
	  throw new Error("eighth inner opacity layer beyond the combined affine depth did not fail closed to CPU");
	const cpuBeforeAffineInnerOpacityRecovery = cpuPresents;
	present(...affineInnerOpacityArgs);
	if(gpuSubmissions !== 74 || cpuPresents !== cpuBeforeAffineInnerOpacityRecovery || destroyedTextures !== createdTextures)
	  throw new Error("valid inner opacity did not recover WebGPU after combined layer-depth fallback");
	const mixedAffineImagePathGlyphArgs = Array(30).fill(false);
	mixedAffineImagePathGlyphArgs[17] = 0;
	mixedAffineImagePathGlyphArgs[22] = 64;
	mixedAffineImagePathGlyphArgs[23] = 2;
	mixedAffineImagePathGlyphArgs[29] = true;
	const cpuBeforeMixedAffineImagePathGlyph = cpuPresents, texturesBeforeMixedAffineImagePathGlyph = createdTextures,
	  passesBeforeMixedAffineImagePathGlyph = renderPasses.length;
	present(...mixedAffineImagePathGlyphArgs);
	const mixedAffineImagePathGlyphPasses = renderPasses.slice(passesBeforeMixedAffineImagePathGlyph);
	const mixedAffineImagePathGlyphVertices = new DataView(uploadedVertices.buffer,uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const mixedAffineImagePathGlyphRecords = new DataView(uploadedImageRecords.buffer,uploadedImageRecords.byteOffset,uploadedImageRecords.byteLength);
	if(gpuSubmissions !== 75 || cpuPresents !== cpuBeforeMixedAffineImagePathGlyph ||
	    createdTextures !== texturesBeforeMixedAffineImagePathGlyph+1 || destroyedTextures !== createdTextures ||
	    mixedAffineImagePathGlyphPasses.length !== 2 || mixedAffineImagePathGlyphPasses[0].draws.length !== 1 ||
	    mixedAffineImagePathGlyphPasses[0].draws[0].count !== 24 || mixedAffineImagePathGlyphPasses[1].draws.length !== 1 ||
	    mixedAffineImagePathGlyphPasses[1].draws[0].count !== 6 || uploadedVertices.byteLength !== 1728 ||
	    mixedAffineImagePathGlyphVertices.getUint32(56,true) !== 6 || mixedAffineImagePathGlyphVertices.getInt32(60,true) !== 0 ||
	    mixedAffineImagePathGlyphVertices.getUint32(488,true) !== 7 || mixedAffineImagePathGlyphVertices.getInt32(492,true) !== 1 ||
	    mixedAffineImagePathGlyphVertices.getUint32(920,true) !== 4 || mixedAffineImagePathGlyphVertices.getInt32(924,true) !== 0 ||
	    uploadedImageRecords.byteLength !== 96 || mixedAffineImagePathGlyphRecords.getInt32(64,true) !== 16 ||
	    uploadedGlyphRecords.byteLength !== 96 || uploadedGlyphMasks.byteLength !== 4 || uploadedImagePixels.byteLength !== 104)
	  throw new Error("ordered image, TPB1 fill and glyph run did not share one affine source pass and resolve:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeMixedAffineImagePathGlyph,createdTextures,destroyedTextures,
	    vertexBytes:uploadedVertices.byteLength,imageRecordBytes:uploadedImageRecords.byteLength,
	    glyphRecordBytes:uploadedGlyphRecords.byteLength,imagePathBytes:uploadedImagePixels.byteLength,
	    kinds:[mixedAffineImagePathGlyphVertices.getUint32(56,true),mixedAffineImagePathGlyphVertices.getUint32(488,true),mixedAffineImagePathGlyphVertices.getUint32(920,true)],
	    auxiliaries:[mixedAffineImagePathGlyphVertices.getInt32(60,true),mixedAffineImagePathGlyphVertices.getInt32(492,true),mixedAffineImagePathGlyphVertices.getInt32(924,true)],
	    passDraws:mixedAffineImagePathGlyphPasses.map(pass=>pass.draws)
	  }));
	const affineAncestorOpacityArgs = Array(31).fill(false);
	affineAncestorOpacityArgs[17] = 0;
	affineAncestorOpacityArgs[22] = 64;
	affineAncestorOpacityArgs[23] = 2;
	affineAncestorOpacityArgs[30] = true;
	const cpuBeforeAffineAncestorOpacity = cpuPresents, texturesBeforeAffineAncestorOpacity = createdTextures,
	  passesBeforeAffineAncestorOpacity = renderPasses.length;
	present(...affineAncestorOpacityArgs);
	const affineAncestorOpacityPasses = renderPasses.slice(passesBeforeAffineAncestorOpacity);
	const affineAncestorOpacityComposites = new DataView(uploadedCompositeVertices.buffer,
	  uploadedCompositeVertices.byteOffset,uploadedCompositeVertices.byteLength);
	const ancestorOpacity = uploadedCompositeVertices.byteLength >= 672 ? affineAncestorOpacityComposites.getFloat32(16,true) : -1;
	const ancestorMode = uploadedCompositeVertices.byteLength >= 672 ? affineAncestorOpacityComposites.getUint32(52,true) : -1;
	const ancestorAffineMode = uploadedCompositeVertices.byteLength >= 672 ? affineAncestorOpacityComposites.getUint32(388,true) : -1;
	if(gpuSubmissions !== 76 || cpuPresents !== cpuBeforeAffineAncestorOpacity ||
	    createdTextures !== texturesBeforeAffineAncestorOpacity+2 || destroyedTextures !== createdTextures ||
	    affineAncestorOpacityPasses.length !== 3 || affineAncestorOpacityPasses.some(pass=>pass.draws.length !== 1) ||
	    affineAncestorOpacityPasses.some(pass=>pass.draws[0].count !== 6) || uploadedCompositeVertices.byteLength !== 672 ||
	    Math.abs(ancestorOpacity-128/255) > 1e-7 || ancestorMode !== 0 || ancestorAffineMode !== 1)
	  throw new Error("ancestor opacity did not receive one affine resolve before compositing to root:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineAncestorOpacity,createdTextures,destroyedTextures,
	    compositeBytes:uploadedCompositeVertices.byteLength,opacity:ancestorOpacity,
	    modes:[ancestorMode,ancestorAffineMode],passDraws:affineAncestorOpacityPasses.map(pass=>pass.draws)
	  }));
	const nestedAffineAncestorOpacityArgs = affineAncestorOpacityArgs.slice();
	nestedAffineAncestorOpacityArgs[24] = 2;
	const cpuBeforeNestedAffineAncestorOpacity = cpuPresents, texturesBeforeNestedAffineAncestorOpacity = createdTextures,
	  passesBeforeNestedAffineAncestorOpacity = renderPasses.length;
	present(...nestedAffineAncestorOpacityArgs);
	const nestedAffineAncestorOpacityPasses = renderPasses.slice(passesBeforeNestedAffineAncestorOpacity);
	const nestedAffineAncestorOpacityComposites = new DataView(uploadedCompositeVertices.buffer,
	  uploadedCompositeVertices.byteOffset,uploadedCompositeVertices.byteLength);
	if(gpuSubmissions !== 77 || cpuPresents !== cpuBeforeNestedAffineAncestorOpacity ||
	    createdTextures !== texturesBeforeNestedAffineAncestorOpacity+3 || destroyedTextures !== createdTextures ||
	    nestedAffineAncestorOpacityPasses.length !== 4 || nestedAffineAncestorOpacityPasses.some(pass=>pass.draws.length !== 1) ||
	    nestedAffineAncestorOpacityPasses.some(pass=>pass.draws[0].count !== 6) || uploadedCompositeVertices.byteLength !== 1008 ||
	    nestedAffineAncestorOpacityComposites.getUint32(52,true) !== 0 ||
	    nestedAffineAncestorOpacityComposites.getUint32(388,true) !== 0 ||
	    nestedAffineAncestorOpacityComposites.getUint32(724,true) !== 1)
	  throw new Error("nested ancestor opacity did not receive affine content before root composition");
	const excessiveAffineAncestorOpacityArgs = affineAncestorOpacityArgs.slice();
	excessiveAffineAncestorOpacityArgs[24] = 8;
	const cpuBeforeExcessiveAffineAncestorOpacity = cpuPresents;
	present(...excessiveAffineAncestorOpacityArgs);
	if(gpuSubmissions !== 77 || cpuPresents !== cpuBeforeExcessiveAffineAncestorOpacity+1)
	  throw new Error("eighth ancestor opacity layer left no bounded affine layer slot");
	const cpuBeforeAffineAncestorOpacityRecovery = cpuPresents;
	present(...affineAncestorOpacityArgs);
	if(gpuSubmissions !== 78 || cpuPresents !== cpuBeforeAffineAncestorOpacityRecovery || destroyedTextures !== createdTextures)
	  throw new Error("valid ancestor opacity recovered no WebGPU frame after combined layer-depth fallback");
	const affineAncestorRoundedClipArgs = Array(32).fill(false);
	affineAncestorRoundedClipArgs[5] = 1;
	affineAncestorRoundedClipArgs[17] = 0;
	affineAncestorRoundedClipArgs[22] = 64;
	affineAncestorRoundedClipArgs[23] = 2;
	affineAncestorRoundedClipArgs[31] = true;
	const cpuBeforeAffineAncestorRoundedClip = cpuPresents, texturesBeforeAffineAncestorRoundedClip = createdTextures,
	  passesBeforeAffineAncestorRoundedClip = renderPasses.length;
	present(...affineAncestorRoundedClipArgs);
	const affineAncestorRoundedClipPasses = renderPasses.slice(passesBeforeAffineAncestorRoundedClip);
	const affineAncestorRoundedClipPrimitive = new DataView(uploadedVertices.buffer,
	  uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const affineAncestorRoundedClipComposite = new DataView(uploadedCompositeVertices.buffer,
	  uploadedCompositeVertices.byteOffset,uploadedCompositeVertices.byteLength);
	if(gpuSubmissions !== 79 || cpuPresents !== cpuBeforeAffineAncestorRoundedClip ||
	    createdTextures !== texturesBeforeAffineAncestorRoundedClip+1 || destroyedTextures !== createdTextures ||
	    affineAncestorRoundedClipPasses.length !== 2 || affineAncestorRoundedClipPasses.some(pass=>pass.draws.length !== 1) ||
	    affineAncestorRoundedClipPasses.some(pass=>pass.draws[0].count !== 6) || uploadedClipRecords.byteLength !== 32 ||
	    affineAncestorRoundedClipPrimitive.getUint32(64,true) !== 0 || affineAncestorRoundedClipPrimitive.getUint32(68,true) !== 0 ||
	    uploadedCompositeVertices.byteLength !== 336 || affineAncestorRoundedClipComposite.getUint32(20,true) !== 0 ||
	    affineAncestorRoundedClipComposite.getUint32(24,true) !== 1 || affineAncestorRoundedClipComposite.getUint32(52,true) !== 1)
	  throw new Error("ancestor rounded clip did not constrain only the affine destination resolve:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineAncestorRoundedClip,createdTextures,destroyedTextures,
	    clipBytes:uploadedClipRecords.byteLength,
	    primitiveClip:[affineAncestorRoundedClipPrimitive.getUint32(64,true),affineAncestorRoundedClipPrimitive.getUint32(68,true)],
	    compositeClip:[affineAncestorRoundedClipComposite.getUint32(20,true),affineAncestorRoundedClipComposite.getUint32(24,true)],
	    mode:affineAncestorRoundedClipComposite.getUint32(52,true),
	    passDraws:affineAncestorRoundedClipPasses.map(pass=>pass.draws)
	  }));
	const affineAncestorRectClipArgs = affineAncestorRoundedClipArgs.slice();
	affineAncestorRectClipArgs[5] = 0;
	const cpuBeforeAffineAncestorRectClip = cpuPresents, texturesBeforeAffineAncestorRectClip = createdTextures,
	  passesBeforeAffineAncestorRectClip = renderPasses.length;
	present(...affineAncestorRectClipArgs);
	const affineAncestorRectClipPasses = renderPasses.slice(passesBeforeAffineAncestorRectClip);
	const affineAncestorRectClipPrimitive = new DataView(uploadedVertices.buffer,
	  uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const affineAncestorRectClipComposite = new DataView(uploadedCompositeVertices.buffer,
	  uploadedCompositeVertices.byteOffset,uploadedCompositeVertices.byteLength);
	if(gpuSubmissions !== 80 || cpuPresents !== cpuBeforeAffineAncestorRectClip ||
	    createdTextures !== texturesBeforeAffineAncestorRectClip+1 || destroyedTextures !== createdTextures ||
	    affineAncestorRectClipPasses.length !== 2 || affineAncestorRectClipPasses.some(pass=>pass.draws.length !== 1) ||
	    affineAncestorRectClipPasses.some(pass=>pass.draws[0].count !== 6) ||
	    affineAncestorRectClipPrimitive.getInt32(24,true) !== 0 || affineAncestorRectClipPrimitive.getInt32(32,true) !== 256 ||
	    affineAncestorRectClipComposite.getFloat32(0,true) !== -1 || affineAncestorRectClipComposite.getFloat32(8,true) !== 0 ||
	    affineAncestorRectClipComposite.getUint32(24,true) !== 0 || affineAncestorRectClipComposite.getUint32(52,true) !== 1)
	  throw new Error("ancestor rect clip did not bound destination resolve while preserving full affine source");
	const affineAncestorPathClipArgs = affineAncestorRectClipArgs.slice();
	affineAncestorPathClipArgs[18] = true;
	const cpuBeforeAffineAncestorPathClip = cpuPresents, texturesBeforeAffineAncestorPathClip = createdTextures,
	  passesBeforeAffineAncestorPathClip = renderPasses.length;
	present(...affineAncestorPathClipArgs);
	const affineAncestorPathClipPasses = renderPasses.slice(passesBeforeAffineAncestorPathClip);
	const affineAncestorPathClipPrimitive = new DataView(uploadedVertices.buffer,
	  uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const affineAncestorPathClipComposite = new DataView(uploadedCompositeVertices.buffer,
	  uploadedCompositeVertices.byteOffset,uploadedCompositeVertices.byteLength);
	if(gpuSubmissions !== 81 || cpuPresents !== cpuBeforeAffineAncestorPathClip ||
	    createdTextures !== texturesBeforeAffineAncestorPathClip+1 || destroyedTextures !== createdTextures ||
	    affineAncestorPathClipPasses.length !== 2 || affineAncestorPathClipPasses.some(pass=>pass.draws.length !== 1) ||
	    affineAncestorPathClipPasses.some(pass=>pass.draws[0].count !== 6) || uploadedClipRecords.byteLength !== 32 ||
	    uploadedImageRecords.byteLength !== 48 || uploadedImagePixels.byteLength !== 88 ||
	    affineAncestorPathClipPrimitive.getUint32(68,true) !== 0 ||
	    affineAncestorPathClipComposite.getUint32(20,true) !== 0 || affineAncestorPathClipComposite.getUint32(24,true) !== 1 ||
	    affineAncestorPathClipComposite.getUint32(52,true) !== 1)
	  throw new Error("ancestor TPB1 clip did not constrain only the affine destination resolve");
	const maximumAffineAncestorRoundedClipsArgs = affineAncestorRoundedClipArgs.slice();
	maximumAffineAncestorRoundedClipsArgs[5] = 8;
	const cpuBeforeMaximumAffineAncestorRoundedClips = cpuPresents, texturesBeforeMaximumAffineAncestorRoundedClips = createdTextures,
	  passesBeforeMaximumAffineAncestorRoundedClips = renderPasses.length;
	present(...maximumAffineAncestorRoundedClipsArgs);
	const maximumAffineAncestorRoundedClipPasses = renderPasses.slice(passesBeforeMaximumAffineAncestorRoundedClips);
	const maximumAffineAncestorRoundedClipComposite = new DataView(uploadedCompositeVertices.buffer,
	  uploadedCompositeVertices.byteOffset,uploadedCompositeVertices.byteLength);
	if(gpuSubmissions !== 82 || cpuPresents !== cpuBeforeMaximumAffineAncestorRoundedClips ||
	    createdTextures !== texturesBeforeMaximumAffineAncestorRoundedClips+1 || destroyedTextures !== createdTextures ||
	    maximumAffineAncestorRoundedClipPasses.length !== 2 || maximumAffineAncestorRoundedClipPasses.some(pass=>pass.draws.length !== 1) ||
	    uploadedClipRecords.byteLength !== 256 || maximumAffineAncestorRoundedClipComposite.getUint32(20,true) !== 0 ||
	    maximumAffineAncestorRoundedClipComposite.getUint32(24,true) !== 8)
	  throw new Error("eight ancestor rounded clips did not remain bounded on the affine resolve");
	const excessiveAffineAncestorRoundedClipsArgs = affineAncestorRoundedClipArgs.slice();
	excessiveAffineAncestorRoundedClipsArgs[5] = 9;
	const cpuBeforeExcessiveAffineAncestorRoundedClips = cpuPresents;
	present(...excessiveAffineAncestorRoundedClipsArgs);
	if(gpuSubmissions !== 82 || cpuPresents !== cpuBeforeExcessiveAffineAncestorRoundedClips+1)
	  throw new Error("ninth ancestor rounded clip did not fail closed before affine submission");
	const cpuBeforeAffineAncestorClipRecovery = cpuPresents;
	present(...affineAncestorPathClipArgs);
	if(gpuSubmissions !== 83 || cpuPresents !== cpuBeforeAffineAncestorClipRecovery || destroyedTextures !== createdTextures)
	  throw new Error("valid ancestor TPB1 clip recovered no WebGPU frame after depth fallback");
	const opacityAffineAncestorRoundedClipArgs = affineAncestorRoundedClipArgs.slice();
	opacityAffineAncestorRoundedClipArgs[24] = 2;
	const cpuBeforeOpacityAffineAncestorRoundedClip = cpuPresents, texturesBeforeOpacityAffineAncestorRoundedClip = createdTextures,
	  passesBeforeOpacityAffineAncestorRoundedClip = renderPasses.length;
	present(...opacityAffineAncestorRoundedClipArgs);
	const opacityAffineAncestorRoundedClipPasses = renderPasses.slice(passesBeforeOpacityAffineAncestorRoundedClip);
	const opacityAffineAncestorRoundedClipComposites = new DataView(uploadedCompositeVertices.buffer,
	  uploadedCompositeVertices.byteOffset,uploadedCompositeVertices.byteLength);
	if(gpuSubmissions !== 84 || cpuPresents !== cpuBeforeOpacityAffineAncestorRoundedClip ||
	    createdTextures !== texturesBeforeOpacityAffineAncestorRoundedClip+3 || destroyedTextures !== createdTextures ||
	    opacityAffineAncestorRoundedClipPasses.length !== 4 || opacityAffineAncestorRoundedClipPasses.some(pass=>pass.draws.length !== 1) ||
	    opacityAffineAncestorRoundedClipPasses.some(pass=>pass.draws[0].count !== 6) || uploadedCompositeVertices.byteLength !== 1008 ||
	    opacityAffineAncestorRoundedClipComposites.getUint32(24,true) !== 0 ||
	    opacityAffineAncestorRoundedClipComposites.getUint32(360,true) !== 0 ||
	    opacityAffineAncestorRoundedClipComposites.getUint32(692,true) !== 0 ||
	    opacityAffineAncestorRoundedClipComposites.getUint32(696,true) !== 1 ||
	    opacityAffineAncestorRoundedClipComposites.getUint32(52,true) !== 0 ||
	    opacityAffineAncestorRoundedClipComposites.getUint32(388,true) !== 0 ||
	    opacityAffineAncestorRoundedClipComposites.getUint32(724,true) !== 1)
	  throw new Error("ancestor rounded clip and opacity tree did not preserve one affine destination resolve");
	const mixedAffineEffectsArgs = Array(33).fill(false);
	mixedAffineEffectsArgs[17] = 0;
	mixedAffineEffectsArgs[22] = 64;
	mixedAffineEffectsArgs[23] = 2;
	mixedAffineEffectsArgs[32] = true;
	const cpuBeforeMixedAffineEffects = cpuPresents, texturesBeforeMixedAffineEffects = createdTextures,
	  passesBeforeMixedAffineEffects = renderPasses.length;
	present(...mixedAffineEffectsArgs);
	const mixedAffineEffectPasses = renderPasses.slice(passesBeforeMixedAffineEffects);
	const mixedAffineEffectVertices = new DataView(uploadedVertices.buffer,
	  uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const mixedAffineEffectKinds = [0,1,2,3,4,5].map(index=>mixedAffineEffectVertices.getUint32(index*432+56,true));
	if(gpuSubmissions !== 85 || cpuPresents !== cpuBeforeMixedAffineEffects ||
	    createdTextures !== texturesBeforeMixedAffineEffects+1 || destroyedTextures !== createdTextures ||
	    mixedAffineEffectPasses.length !== 2 || mixedAffineEffectPasses[0].draws.length !== 1 ||
	    mixedAffineEffectPasses[0].draws[0].count !== 36 || mixedAffineEffectPasses[1].draws.length !== 1 ||
	    mixedAffineEffectPasses[1].draws[0].count !== 6 || uploadedVertices.byteLength !== 2592 ||
	    mixedAffineEffectKinds.join(",") !== "6,3,5,2,4,4" || uploadedImageRecords.byteLength !== 48 ||
	    uploadedImagePixels.byteLength !== 16 || uploadedGradientRecords.byteLength !== 48 ||
	    uploadedShadowRecords.byteLength !== 64 || uploadedGlyphRecords.byteLength !== 96 ||
	    uploadedGlyphMasks.byteLength !== 4)
	  throw new Error("ordered image, gradient, zero-blur shadow, border and glyph did not share one affine source pass and resolve:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeMixedAffineEffects,createdTextures,destroyedTextures,
	    vertexBytes:uploadedVertices.byteLength,kinds:mixedAffineEffectKinds,
	    imageBytes:uploadedImageRecords.byteLength,imagePixelBytes:uploadedImagePixels.byteLength,
	    gradientBytes:uploadedGradientRecords.byteLength,shadowBytes:uploadedShadowRecords.byteLength,
	    glyphBytes:uploadedGlyphRecords.byteLength,maskBytes:uploadedGlyphMasks.byteLength,
	    passDraws:mixedAffineEffectPasses.map(pass=>pass.draws)
	  }));
	const nineRadiusSixteenShadowsArgs = Array(33).fill(false);
	nineRadiusSixteenShadowsArgs[11] = true;
	nineRadiusSixteenShadowsArgs[22] = 64;
	nineRadiusSixteenShadowsArgs[25] = 16;
	nineRadiusSixteenShadowsArgs[26] = 8;
	const cpuBeforeNineRadiusSixteenShadows = cpuPresents,
	  passesBeforeNineRadiusSixteenShadows = renderPasses.length;
	present(...nineRadiusSixteenShadowsArgs);
	const nineRadiusSixteenShadowPasses = renderPasses.slice(passesBeforeNineRadiusSixteenShadows);
	const nineRadiusSixteenShadowRecords = new DataView(uploadedShadowRecords.buffer,
	  uploadedShadowRecords.byteOffset,uploadedShadowRecords.byteLength);
	if(gpuSubmissions !== 86 || cpuPresents !== cpuBeforeNineRadiusSixteenShadows ||
	    nineRadiusSixteenShadowPasses.length !== 1 || nineRadiusSixteenShadowPasses[0].draws.length !== 1 ||
	    nineRadiusSixteenShadowPasses[0].draws[0].count !== 54 || uploadedVertices.byteLength !== 3888 ||
	    uploadedShadowRecords.byteLength !== 576 || nineRadiusSixteenShadowRecords.getInt32(568,true) !== 16)
	  throw new Error("nine ordered device-radius-sixteen shadows did not submit through WebGPU:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeNineRadiusSixteenShadows,
	    vertexBytes:uploadedVertices.byteLength,shadowBytes:uploadedShadowRecords.byteLength,
	    finalRadius:uploadedShadowRecords.byteLength >= 576 ? nineRadiusSixteenShadowRecords.getInt32(568,true) : -1,
	    passDraws:nineRadiusSixteenShadowPasses.map(pass=>pass.draws)
	  }));
	const maximumRadiusSixteenShadowsArgs = nineRadiusSixteenShadowsArgs.slice();
	maximumRadiusSixteenShadowsArgs[26] = 63;
	const cpuBeforeMaximumRadiusSixteenShadows = cpuPresents,
	  passesBeforeMaximumRadiusSixteenShadows = renderPasses.length;
	present(...maximumRadiusSixteenShadowsArgs);
	const maximumRadiusSixteenShadowPasses = renderPasses.slice(passesBeforeMaximumRadiusSixteenShadows);
	const maximumRadiusSixteenShadowRecords = new DataView(uploadedShadowRecords.buffer,
	  uploadedShadowRecords.byteOffset,uploadedShadowRecords.byteLength);
	const maximumRadiusSixteenShadowVertices = new DataView(uploadedVertices.buffer,
	  uploadedVertices.byteOffset,uploadedVertices.byteLength);
	if(gpuSubmissions !== 87 || cpuPresents !== cpuBeforeMaximumRadiusSixteenShadows ||
	    maximumRadiusSixteenShadowPasses.length !== 1 || maximumRadiusSixteenShadowPasses[0].draws.length !== 1 ||
	    maximumRadiusSixteenShadowPasses[0].draws[0].count !== 384 || uploadedVertices.byteLength !== 27648 ||
	    uploadedShadowRecords.byteLength !== 4096 || maximumRadiusSixteenShadowRecords.getInt32(4088,true) !== 16 ||
	    maximumRadiusSixteenShadowVertices.getInt32(27276,true) !== 63)
	  throw new Error("sixty-four ordered device-radius-sixteen shadows did not retain exact bounded records");
	const excessiveRadiusSixteenShadowsArgs = nineRadiusSixteenShadowsArgs.slice();
	excessiveRadiusSixteenShadowsArgs[26] = 64;
	const cpuBeforeExcessiveRadiusSixteenShadows = cpuPresents;
	present(...excessiveRadiusSixteenShadowsArgs);
	if(gpuSubmissions !== 87 || cpuPresents !== cpuBeforeExcessiveRadiusSixteenShadows+1)
	  throw new Error("sixty-fifth device-radius-sixteen shadow did not fail closed before WebGPU submission");
	const singleRadiusSixteenShadowArgs = nineRadiusSixteenShadowsArgs.slice();
	singleRadiusSixteenShadowArgs[26] = 0;
	const cpuBeforeShadowRecordRecovery = cpuPresents;
	present(...singleRadiusSixteenShadowArgs);
	if(gpuSubmissions !== 88 || cpuPresents !== cpuBeforeShadowRecordRecovery || uploadedShadowRecords.byteLength !== 64)
	  throw new Error("valid radius-sixteen shadow recovered no WebGPU frame after record-count fallback");
	const sequentialAffineLayersArgs = Array(34).fill(false);
	sequentialAffineLayersArgs[17] = 0;
	sequentialAffineLayersArgs[22] = 64;
	sequentialAffineLayersArgs[23] = 2;
	sequentialAffineLayersArgs[33] = 2;
	const cpuBeforeSequentialAffineLayers = cpuPresents, texturesBeforeSequentialAffineLayers = createdTextures,
	  passesBeforeSequentialAffineLayers = renderPasses.length;
	present(...sequentialAffineLayersArgs);
	const sequentialAffineLayerPasses = renderPasses.slice(passesBeforeSequentialAffineLayers);
	if(gpuSubmissions !== 89 || cpuPresents !== cpuBeforeSequentialAffineLayers ||
	    createdTextures !== texturesBeforeSequentialAffineLayers+2 || destroyedTextures !== createdTextures ||
	    sequentialAffineLayerPasses.length !== 4 || sequentialAffineLayerPasses.some(pass=>pass.draws.length !== 1) ||
	    sequentialAffineLayerPasses.some(pass=>pass.draws[0].count !== 6) || uploadedVertices.byteLength !== 864 ||
	    uploadedCompositeVertices.byteLength !== 672)
	  throw new Error("two sequential affine layers did not render and resolve in canonical order:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeSequentialAffineLayers,createdTextures,destroyedTextures,
	    vertexBytes:uploadedVertices.byteLength,compositeBytes:uploadedCompositeVertices.byteLength,
	    passDraws:sequentialAffineLayerPasses.map(pass=>pass.draws)
	  }));
	const maximumSequentialAffineLayersArgs = sequentialAffineLayersArgs.slice();
	maximumSequentialAffineLayersArgs[33] = 8;
	const cpuBeforeMaximumSequentialAffineLayers = cpuPresents, texturesBeforeMaximumSequentialAffineLayers = createdTextures,
	  passesBeforeMaximumSequentialAffineLayers = renderPasses.length;
	present(...maximumSequentialAffineLayersArgs);
	const maximumSequentialAffineLayerPasses = renderPasses.slice(passesBeforeMaximumSequentialAffineLayers);
	if(gpuSubmissions !== 90 || cpuPresents !== cpuBeforeMaximumSequentialAffineLayers ||
	    createdTextures !== texturesBeforeMaximumSequentialAffineLayers+8 || destroyedTextures !== createdTextures ||
	    maximumSequentialAffineLayerPasses.length !== 16 || maximumSequentialAffineLayerPasses.some(pass=>pass.draws.length !== 1) ||
	    maximumSequentialAffineLayerPasses.some(pass=>pass.draws[0].count !== 6) || uploadedVertices.byteLength !== 3456 ||
	    uploadedCompositeVertices.byteLength !== 2688)
	  throw new Error("eight sequential affine layers did not retain the bounded root-plus-eight layer contract");
	const excessiveSequentialAffineLayersArgs = sequentialAffineLayersArgs.slice();
	excessiveSequentialAffineLayersArgs[33] = 9;
	const cpuBeforeExcessiveSequentialAffineLayers = cpuPresents;
	present(...excessiveSequentialAffineLayersArgs);
	if(gpuSubmissions !== 90 || cpuPresents !== cpuBeforeExcessiveSequentialAffineLayers+1)
	  throw new Error("ninth sequential affine layer did not fail closed before WebGPU submission");
	const cpuBeforeSequentialAffineRecovery = cpuPresents;
	present(...sequentialAffineLayersArgs);
	if(gpuSubmissions !== 91 || cpuPresents !== cpuBeforeSequentialAffineRecovery || destroyedTextures !== createdTextures)
	  throw new Error("two valid sequential affine layers recovered no WebGPU frame after layer-count fallback");
	const nestedAffineLayersArgs = Array(35).fill(false);
	nestedAffineLayersArgs[17] = 0;
	nestedAffineLayersArgs[22] = 64;
	nestedAffineLayersArgs[23] = 2;
	nestedAffineLayersArgs[34] = 2;
	const cpuBeforeNestedAffineLayers = cpuPresents, texturesBeforeNestedAffineLayers = createdTextures,
	  passesBeforeNestedAffineLayers = renderPasses.length;
	present(...nestedAffineLayersArgs);
	const nestedAffineLayerPasses = renderPasses.slice(passesBeforeNestedAffineLayers);
	const nestedAffineLayerComposites = new DataView(uploadedCompositeVertices.buffer,
	  uploadedCompositeVertices.byteOffset,uploadedCompositeVertices.byteLength);
	if(gpuSubmissions !== 92 || cpuPresents !== cpuBeforeNestedAffineLayers ||
	    createdTextures !== texturesBeforeNestedAffineLayers+2 || destroyedTextures !== createdTextures ||
	    nestedAffineLayerPasses.length !== 3 || nestedAffineLayerPasses.some(pass=>pass.draws.length !== 1) ||
	    nestedAffineLayerPasses.some(pass=>pass.draws[0].count !== 6) || uploadedVertices.byteLength !== 432 ||
	    nestedAffineLayerPasses[0].descriptor.colorAttachments[0].view.textureDescriptor.label !== "tetra-surface-webgpu-opacity-layer-2" ||
	    nestedAffineLayerPasses[1].descriptor.colorAttachments[0].view.textureDescriptor.label !== "tetra-surface-webgpu-opacity-layer-1" ||
	    nestedAffineLayerPasses[2].descriptor.colorAttachments[0].view.textureDescriptor !== undefined ||
	    uploadedCompositeVertices.byteLength !== 672 || nestedAffineLayerComposites.getInt32(28,true) !== 65536 ||
	    nestedAffineLayerComposites.getInt32(32,true) !== 65536 || nestedAffineLayerComposites.getUint32(52,true) !== 1 ||
	    nestedAffineLayerComposites.getInt32(364,true) !== 65536 || nestedAffineLayerComposites.getInt32(368,true) !== 0 ||
	    nestedAffineLayerComposites.getInt32(372,true) !== 65536 || nestedAffineLayerComposites.getInt32(376,true) !== 65536 ||
	    nestedAffineLayerComposites.getInt32(380,true) !== 128 || nestedAffineLayerComposites.getInt32(384,true) !== 0 ||
	    nestedAffineLayerComposites.getUint32(388,true) !== 1)
	  throw new Error("two nested affine matrices did not resolve inner texture into outer texture before root composition:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeNestedAffineLayers,createdTextures,destroyedTextures,
	    vertexBytes:uploadedVertices.byteLength,compositeBytes:uploadedCompositeVertices.byteLength,
	    passDraws:nestedAffineLayerPasses.map(pass=>pass.draws)
	  }));
	const maximumNestedAffineLayersArgs = nestedAffineLayersArgs.slice();
	maximumNestedAffineLayersArgs[34] = 8;
	const cpuBeforeMaximumNestedAffineLayers = cpuPresents, texturesBeforeMaximumNestedAffineLayers = createdTextures,
	  passesBeforeMaximumNestedAffineLayers = renderPasses.length;
	present(...maximumNestedAffineLayersArgs);
	const maximumNestedAffineLayerPasses = renderPasses.slice(passesBeforeMaximumNestedAffineLayers);
	if(gpuSubmissions !== 93 || cpuPresents !== cpuBeforeMaximumNestedAffineLayers ||
	    createdTextures !== texturesBeforeMaximumNestedAffineLayers+8 || destroyedTextures !== createdTextures ||
	    maximumNestedAffineLayerPasses.length !== 9 || maximumNestedAffineLayerPasses.some(pass=>pass.draws.length !== 1) ||
	    maximumNestedAffineLayerPasses.some(pass=>pass.draws[0].count !== 6) || uploadedVertices.byteLength !== 432 ||
	    uploadedCompositeVertices.byteLength !== 2688)
	  throw new Error("eight nested affine matrices did not retain the bounded root-plus-eight recursive layer contract");
	const excessiveNestedAffineLayersArgs = nestedAffineLayersArgs.slice();
	excessiveNestedAffineLayersArgs[34] = 9;
	const cpuBeforeExcessiveNestedAffineLayers = cpuPresents;
	present(...excessiveNestedAffineLayersArgs);
	if(gpuSubmissions !== 93 || cpuPresents !== cpuBeforeExcessiveNestedAffineLayers+1)
	  throw new Error("ninth nested affine matrix did not fail closed before WebGPU submission");
	const cpuBeforeNestedAffineRecovery = cpuPresents;
	present(...nestedAffineLayersArgs);
	if(gpuSubmissions !== 94 || cpuPresents !== cpuBeforeNestedAffineRecovery || destroyedTextures !== createdTextures)
	  throw new Error("two valid nested affine matrices recovered no WebGPU frame after depth fallback");
	const affineBlurArgs = affineZeroBlurShadowArgs.slice();
	affineBlurArgs[25] = 16;
	const cpuBeforeAffineBlur = cpuPresents, texturesBeforeAffineBlur = createdTextures,
	  passesBeforeAffineBlur = renderPasses.length;
	present(...affineBlurArgs);
	const affineBlurPasses = renderPasses.slice(passesBeforeAffineBlur);
	const affineBlurVertex = new DataView(uploadedVertices.buffer,
	  uploadedVertices.byteOffset,uploadedVertices.byteLength);
	const affineBlurRecord = new DataView(uploadedShadowRecords.buffer,
	  uploadedShadowRecords.byteOffset,uploadedShadowRecords.byteLength);
	if(gpuSubmissions !== 95 || cpuPresents !== cpuBeforeAffineBlur ||
	    createdTextures !== texturesBeforeAffineBlur+1 || destroyedTextures !== createdTextures ||
	    affineBlurPasses.length !== 2 || affineBlurPasses[0].draws.length !== 1 ||
	    affineBlurPasses[0].draws[0].count !== 6 || affineBlurPasses[1].draws.length !== 1 ||
	    affineBlurPasses[1].draws[0].count !== 6 || uploadedVertices.byteLength !== 432 ||
	    uploadedCompositeVertices.byteLength !== 336 || affineBlurVertex.getUint32(56,true) !== 5 ||
	    affineBlurVertex.getUint32(68,true) !== 0 || uploadedShadowRecords.byteLength !== 64 ||
	    affineBlurRecord.getInt32(0,true) !== 128 || affineBlurRecord.getInt32(4,true) !== 128 ||
	    affineBlurRecord.getInt32(8,true) !== 256 || affineBlurRecord.getInt32(12,true) !== 256 ||
	    affineBlurRecord.getInt32(32,true) !== 0 || affineBlurRecord.getInt32(36,true) !== 0 ||
	    affineBlurRecord.getInt32(40,true) !== 4 || affineBlurRecord.getInt32(44,true) !== 4 ||
	    affineBlurRecord.getInt32(56,true) !== 16)
	  throw new Error("radius-sixteen shadow did not blur in source space before one affine resolve:"+JSON.stringify({
	    gpuSubmissions,cpuPresents,cpuBeforeAffineBlur,createdTextures,destroyedTextures,
	    vertexBytes:uploadedVertices.byteLength,compositeBytes:uploadedCompositeVertices.byteLength,
	    kind:affineBlurVertex.getUint32(56,true),clipCount:affineBlurVertex.getUint32(68,true),
	    bounds:Array.from({length:4},(_,index)=>affineBlurRecord.getInt32(index*4,true)),
	    work:Array.from({length:4},(_,index)=>affineBlurRecord.getInt32(32+index*4,true)),
	    blur:affineBlurRecord.getInt32(56,true),passes:affineBlurPasses.map(pass=>pass.draws)
	  }));
	loseControlledDevice({ reason: "destroyed", message: "controlled loss" });
  for(let index=0;index<20&&!states.some(state=>state.state==="device-lost");index++)await Promise.resolve();
  if(!states.some(state=>state.state==="device-lost"))throw new Error("controlled device loss was not observed");
  if(gpuCanvas.style.display !== "none" || canvas.style.display !== "")throw new Error("device loss did not restore exact CPU canvas display");
  const cpuBeforeFallback = cpuPresents;
  present();
  if(cpuPresents !== cpuBeforeFallback+1)throw new Error("device-loss frame did not use CPU fallback");
  result.textContent="exit:0";
})().catch(error=>{result.textContent="error:"+error.message;});
</script></body></html>`
	if err := os.WriteFile(filepath.Join(tmp, "index.html"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	pageURL := (&url.URL{Scheme: "file", Path: filepath.Join(tmp, "index.html")}).String()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	debugPort := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	profile := ChromiumProfile(t)
	browserLog, err := os.Create(filepath.Join(profile, "browser.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer browserLog.Close()
	browser := exec.Command(chromium, "--headless", "--no-sandbox", "--disable-dev-shm-usage",
		"--allow-file-access-from-files", "--enable-unsafe-webgpu",
		"--remote-debugging-port="+strconv.Itoa(debugPort), "--user-data-dir="+profile, "about:blank")
	browser.Stderr = browserLog
	browser.Env = append(os.Environ(), "TMPDIR="+profile)
	if err := browser.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = browser.Process.Kill(); _, _ = browser.Process.Wait() }()
	endpoint := ChromiumEndpoint(debugPort)
	if endpoint == "" {
		output, _ := os.ReadFile(browserLog.Name())
		t.Fatalf("real Chromium CDP endpoint did not become ready:\n%s", output)
	}
	helper := filepath.Join(repoRoot, "scripts", "tools", "chromium_wait_result.mjs")
	output, err := exec.Command(node, helper, endpoint, "60000", "", pageURL).CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "exit:0" {
		t.Fatalf("real WebGPU canonical DisplayList promotion failed: err=%v output=%q", err, output)
	}
}

// Chromium creates SingletonSocket under TMPDIR. Keep the path short and
// the browser profile outside the directory served by the test HTTP server.
func ChromiumProfile(t *testing.T) string {
	t.Helper()
	root := os.TempDir()
	if runtime.GOOS != "windows" {
		root = "/tmp"
	}
	profile, err := os.MkdirTemp(root, "tetra-webgpu-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(profile) })
	return profile
}

// ChromiumEndpoint waits for the initial tab, including software GPU startup.
func ChromiumEndpoint(debugPort int) string {
	type target struct {
		Type                 string `json:"type"`
		URL                  string `json:"url"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	endpoint := ""
	client := &http.Client{Timeout: 250 * time.Millisecond}
	deadline := time.Now().Add(20 * time.Second)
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
	return endpoint
}
