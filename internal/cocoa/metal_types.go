//go:build darwin

package cocoa

import (
	"structs"
	"sync"
	"time"
	"unsafe"

	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

const metalShaderSource = `
#include <metal_stdlib>
using namespace metal;

struct Inst {
    float4 rect;
    float4 color;
    float radius;
    float pad0;
    float2 params;
    float4 uv;
    float4 clip;
    float4 localRect;
    float affine[6];
    float inverse[6];
};

struct VSOut {
    float4 position [[position]];
    float2 point;
    float2 localPoint;
    float2 uv;
    uint instance [[flat]];
};

vertex VSOut go_ui_vertex(
    uint vid [[vertex_id]],
    uint iid [[instance_id]],
    const device Inst *instances [[buffer(0)]],
    constant float2 &size [[buffer(1)]]
) {
    Inst inst = instances[iid];
    float2 corner = float2(float(vid & 1u), float(vid >> 1u));
    float2 localPoint = inst.localRect.xy + corner * inst.localRect.zw;
    float2 point = float2(
        inst.affine[0] * localPoint.x + inst.affine[2] * localPoint.y + inst.affine[4],
        inst.affine[1] * localPoint.x + inst.affine[3] * localPoint.y + inst.affine[5]
    );
    VSOut out;
    out.position = float4(
        point / size * float2(2.0, -2.0) + float2(-1.0, 1.0),
        0.0,
        1.0
    );
    out.point = point;
    out.localPoint = localPoint;
    out.uv = inst.uv.xy + corner * inst.uv.zw;
    out.instance = iid;
    return out;
}

float roundedDistance(float2 p, float4 rect, float radius) {
    float2 halfSize = rect.zw * 0.5;
    float2 q = p - rect.xy - halfSize;
    float2 a = abs(q) - halfSize + radius;
    return length(max(a, float2(0.0))) + min(max(a.x, a.y), 0.0) - radius;
}

bool outsideClip(VSOut in, Inst inst) {
    return in.point.x < inst.clip.x || in.point.y < inst.clip.y ||
        in.point.x >= inst.clip.z || in.point.y >= inst.clip.w;
}

float fillCoverage(VSOut in, Inst inst) {
    float distance = roundedDistance(in.localPoint, inst.localRect, inst.radius);
    if (inst.params.x > 0.5) {
        return saturate(inst.params.y * 0.5 + 0.5 - abs(distance));
    }
    return saturate(0.5 - distance);
}

fragment float4 go_ui_fragment(
    VSOut in [[stage_in]],
    const device Inst *instances [[buffer(0)]],
    texture2d<float> texture [[texture(0)]],
    sampler textureSampler [[sampler(0)]]
) {
    Inst inst = instances[in.instance];
    if (outsideClip(in, inst)) {
        discard_fragment();
    }

    float mode = inst.params.x;
    float4 sourceColor;
    if (mode > 3.5) {
        return texture.sample(textureSampler, in.uv);
    }
    if (mode > 2.5) {
        float4 sampled = texture.sample(textureSampler, in.uv);
        float alpha = sampled.r * inst.color.a;
        return float4(inst.color.rgb * alpha, alpha);
    }
    if (mode > 1.5) {
        float4 sampled = texture.sample(textureSampler, in.uv);
        float alpha = sampled.a * inst.color.a;
        return float4(sampled.rgb * alpha, alpha);
    }

    float coverage = fillCoverage(in, inst);
    float alpha = coverage * inst.color.a;
    return float4(inst.color.rgb * alpha, alpha);
}

fragment float4 go_ui_fragment_shape(
    VSOut in [[stage_in]],
    const device Inst *instances [[buffer(0)]]
) {
    Inst inst = instances[in.instance];
    if (outsideClip(in, inst)) {
        discard_fragment();
    }
    float alpha = fillCoverage(in, inst) * inst.color.a;
    return float4(inst.color.rgb * alpha, alpha);
}

fragment float4 go_ui_fragment_image(
    VSOut in [[stage_in]],
    const device Inst *instances [[buffer(0)]],
    texture2d<float> texture [[texture(0)]],
    sampler textureSampler [[sampler(0)]]
) {
    Inst inst = instances[in.instance];
    if (outsideClip(in, inst)) {
        discard_fragment();
    }
    float4 sampled = texture.sample(textureSampler, in.uv);
    float alpha = sampled.a * inst.color.a;
    return float4(sampled.rgb * alpha, alpha);
}

fragment float4 go_ui_fragment_text(
    VSOut in [[stage_in]],
    const device Inst *instances [[buffer(0)]],
    texture2d<float> texture [[texture(0)]],
    sampler textureSampler [[sampler(0)]]
) {
    Inst inst = instances[in.instance];
    if (outsideClip(in, inst)) {
        discard_fragment();
    }
    float alpha = texture.sample(textureSampler, in.uv).r * inst.color.a;
    return float4(inst.color.rgb * alpha, alpha);
}
`

const metalPathShaderSource = `
#include <metal_stdlib>
using namespace metal;

struct PathVertex {
    float2 position;
    float t;
    float pad;
    float4 color;
};

struct PathVSOut {
    float4 position [[position]];
    float4 color;
    float t;
};

vertex PathVSOut go_ui_path_vertex(
    uint vid [[vertex_id]],
    const device PathVertex *vertices [[buffer(0)]],
    constant float2 &size [[buffer(1)]]
) {
    PathVertex input = vertices[vid];
    PathVSOut out;
    out.position = float4(
        input.position / size * float2(2.0, -2.0) + float2(-1.0, 1.0),
        0.0,
        1.0
    );
    out.color = input.color;
    out.t = input.t;
    return out;
}

fragment float4 go_ui_path_solid_fragment(PathVSOut in [[stage_in]]) {
    float alpha = in.color.a;
    return float4(in.color.rgb * alpha, alpha);
}

fragment float4 go_ui_path_gradient_fragment(
    PathVSOut in [[stage_in]],
    texture2d<float> gradientTexture [[texture(0)]],
    sampler gradientSampler [[sampler(0)]]
) {
    float u = (clamp(in.t, 0.0, 1.0) * 255.0 + 0.5) / 256.0;
    float4 color = gradientTexture.sample(gradientSampler, float2(u, 0.5));
    return float4(color.rgb * color.a, color.a);
}
`

const (
	mtlPixelFormatBGRA8Unorm       = 80
	mtlPixelFormatRGBA8Unorm       = 70
	mtlPixelFormatR8Unorm          = 10
	mtlLoadActionClear             = 2
	mtlStoreActionStore            = 1
	mtlPrimitiveTriangleStrip      = 4
	mtlBlendFactorOne              = 1
	mtlBlendFactorOneMinusSrcAlpha = 5
	mtlTextureUsageShaderRead      = 1
	mtlStorageModeShared           = 0
	nsViewWidthSizable             = 1 << 1
	nsViewHeightSizable            = 1 << 4
)

type metalRegion struct {
	_       structs.HostLayout
	X, Y, Z uint
	W, H, D uint
}

type metalClearColor struct {
	R, G, B, A float64
}

type metalFloat2 struct {
	_      structs.HostLayout
	Width  float32
	Height float32
}

type metalInstance struct {
	rect      [4]float32
	color     [4]float32
	radius    float32
	_         float32
	params    [2]float32
	uv        [4]float32
	clip      [4]float32
	localRect [4]float32
	affine    [6]float32
	inverse   [6]float32
}

type metalCommand struct {
	texture uintptr
}

type metalDrawGroup struct {
	texture uintptr
	start   uintptr
	count   uintptr
	class   metalDrawClass
}

type metalDrawClass uint8

const (
	metalDrawShape metalDrawClass = iota
	metalDrawImage
	metalDrawText
	metalDrawMixed
)

type metalCanvasState struct {
	offsetX float32
	offsetY float32
	matrix  view.Matrix
	alpha   float32
	clip    view.Rect
}

type metalTexture struct {
	texture uintptr
	width   float32
	height  float32
	bytes   int
	lastUse uint64
}

type metalTextKey struct {
	text      string
	size      float32
	bold      bool
	italic    bool
	monospace bool
	scale     float32
}

type metalTextGlyphKey struct {
	font      string
	id        uint16
	size      float32
	bold      bool
	italic    bool
	monospace bool
	scale     float32
	subpixel  uint8
}

type metalTextAtlas struct {
	texture   metalTexture
	x, y      int
	rowHeight int
}

type metalTextEntry struct {
	atlas     *metalTextAtlas
	texture   *metalTexture
	x, y      int
	width     int
	height    int
	dipWidth  float32
	dipHeight float32
	baseline  float32
}

type metalTextGlyph struct {
	atlas     *metalTextAtlas
	x, y      int
	width     int
	height    int
	left      float32
	top       float32
	dipWidth  float32
	dipHeight float32
}

type metalTextGlyphDraw struct {
	glyph *metalTextGlyph
	x, y  float32
}

type metalTextGlyphLayout struct {
	glyphs []metalTextGlyphDraw
	size   view.Size
}

type metalDrawableState struct {
	appliedGeneration uint64
}

type metalFrameSnapshot struct {
	commands  []metalCommand
	instances []metalInstance
	textures  []uintptr
	valid     bool
}

type metalLayerRender struct {
	target    uintptr
	width     uint32
	height    uint32
	commands  []metalCommand
	instances []metalInstance
	base      uintptr
}

type metalOccluder struct {
	rect  view.Rect
	index int
}

type metalDrawablePrefetcher struct {
	layer    uintptr
	requests chan struct{}
	results  chan uintptr
	stop     chan struct{}
	done     chan struct{}
}

type metalFrameStatsConfig struct {
	enabled   bool
	threshold time.Duration
}

type metalFrameSample struct {
	frame          uint64
	started        time.Time
	drawable       time.Duration
	layout         time.Duration
	view           time.Duration
	cull           time.Duration
	encode         time.Duration
	groups         int
	total          time.Duration
	changed        bool
	snapshotReused bool
	presentReused  bool
	culled         uint64
	split          uint64
}

type metalDamage struct {
	generation uint64
	rects      []view.Rect
	full       bool
}

type metalRenderer struct {
	mu                   sync.Mutex
	device               uintptr
	queue                uintptr
	completion           uintptr
	completionSeq        uint64
	layer                uintptr
	superlayer           uintptr
	library              uintptr
	pipeline             uintptr
	shapePipeline        uintptr
	imagePipeline        uintptr
	textPipeline         uintptr
	sampler              uintptr
	selPipeline          objc.SEL
	selTexture           objc.SEL
	selDraw              objc.SEL
	selTarget            objc.SEL
	selLoad              objc.SEL
	selStore             objc.SEL
	selSampler           objc.SEL
	selVertexBytes       objc.SEL
	selVertexBuf         objc.SEL
	selFragBuf           objc.SEL
	selEnd               objc.SEL
	selEncoder           objc.SEL
	selCommandBuffer     objc.SEL
	selPresent           objc.SEL
	selCommit            objc.SEL
	selSignal            objc.SEL
	selDrawableTexture   objc.SEL
	shared               bool
	empty                uintptr
	prefetcher           *metalDrawablePrefetcher
	width                float32
	height               float32
	scale                float32
	transparent          bool
	measure              *bitmapCanvas
	textures             map[*view.Image]*metalTexture
	textMasks            map[metalTextKey]*metalTextEntry
	textGlyphs           map[metalTextGlyphKey]*metalTextGlyph
	textLayouts          map[metalTextKey]*metalTextGlyphLayout
	textMeasures         map[metalTextKey]view.Size
	glyphScratch         glyphScratch
	textFallbacks        map[metalTextKey]*metalTexture
	textAtlases          []*metalTextAtlas
	textureBytes         int
	textureClock         uint64
	buffers              [3]uintptr
	bufferSizes          [3]int
	bufferSlot           int
	instanceData         []byte
	instanceBuf          uintptr
	instanceSlot         int
	bufferSignals        [3]uint64
	instanceReuse        uint64
	snapshot             metalFrameSnapshot
	presentReuse         uint64
	snapshotReuse        uint64
	paintedFrames        uint64
	sourceGeneration     uint64
	renderFrame          uint64
	frameStats           metalFrameStatsConfig
	pendingLayers        []metalLayerRender
	layerInstances       []metalInstance
	layerBatches         uint64
	cullFlags            []bool
	occluders            []metalOccluder
	culledDraws          uint64
	splitCommands        []metalCommand
	splitInstances       []metalInstance
	fragmentA            []view.Rect
	fragmentB            []view.Rect
	splitDraws           uint64
	reorderedCommands    []metalCommand
	reorderedInstances   []metalInstance
	keepOrder            []int
	deferOrder           []int
	boundsBuckets        map[int64][]view.Rect
	drawables            map[uintptr]*metalDrawableState
	damage               []metalDamage
	generation           uint64
	drawCache            map[metalDrawCacheKey]*metalDrawCacheEntry
	drawCacheBytes       int
	drawCacheClock       uint64
	pathLibrary          uintptr
	pathSolidPipeline    uintptr
	pathGradientPipeline uintptr
	pathTextures         map[metalDrawCacheKey]*metalPathTexture
	pathTextureBytes     int
	pathTextureClock     uint64
	framePathTextures    []uintptr
	pathSynchronous      bool
	frameCanvas          metalWindowCanvas
	pass                 uintptr
	attachment           uintptr
	groups               []metalDrawGroup
	lastFrameGroups      int
}

var (
	metalRuntimeOnce  sync.Once
	metalRuntimeErr   error
	metalMsgSend      uintptr
	metalPoolPush     uintptr
	metalPoolPop      uintptr
	createMetalDevice func() uintptr
	metalNextDrawable = func(layer uintptr) uintptr {
		return sendObject(layer, "nextDrawable")
	}

	metalSetSize       func(uintptr, objc.SEL, nsSize)
	metalSetRect       func(uintptr, objc.SEL, nsRect)
	metalSetFloat      func(uintptr, objc.SEL, float64)
	metalSetClearColor func(uintptr, objc.SEL, metalClearColor)
	metalReplaceRegion func(uintptr, objc.SEL, metalRegion, uint, unsafe.Pointer, uint)
	metalGetBytes      func(uintptr, objc.SEL, unsafe.Pointer, uint, metalRegion, uint)
	metalContents      func(uintptr, objc.SEL) unsafe.Pointer

	metalObjectCacheMu sync.Mutex
	metalObjectCache   = make(map[uintptr]metalSharedObjects)
)

type metalSharedObjects struct {
	library       uintptr
	pipeline      uintptr
	shapePipeline uintptr
	imagePipeline uintptr
	textPipeline  uintptr
	sampler       uintptr
}

type metalWindowCanvas struct {
	renderer      *metalRenderer
	state         metalCanvasState
	stack         []metalCanvasState
	allowPartial  bool
	pendingFull   bool
	hasPending    bool
	dirtyKnown    bool
	rootRegions   []view.Rect
	damagePartial bool
	explicitDirty bool
	regions       []view.Rect
	skipRootClip  bool
	commands      []metalCommand
	instances     []metalInstance
	pending       []view.Rect
}

var (
	_ view.PartialCanvas     = (*metalWindowCanvas)(nil)
	_ view.DirtyRegionCanvas = (*metalWindowCanvas)(nil)
	_ view.DirtyIntentCanvas = (*metalWindowCanvas)(nil)
)
