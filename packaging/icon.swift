import AppKit
let out = URL(fileURLWithPath: CommandLine.arguments[1])
let image = NSImage(contentsOfFile:"web/logo.svg")!
for scale in [1,2] {
    for points in [16,32,128,256,512] {
        let dim = points * scale
        let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: dim, pixelsHigh: dim, bitsPerSample:8,samplesPerPixel:4,hasAlpha:true,isPlanar:false,colorSpaceName:.deviceRGB,bytesPerRow:0,bitsPerPixel:0)!
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep:rep)!
        let size = CGFloat(dim)
        image.draw(in:NSRect(x:size*0.083,y:size*0.083,width:size*0.834,height:size*0.834))
        NSGraphicsContext.restoreGraphicsState()
        let filename="icon_\(points)x\(points)" + (scale == 2 ? "@2x" : "") + ".png"
        try rep.representation(using:.png,properties:[:])!.write(to:out.appendingPathComponent(filename))
    }
}
func chunk(_ name:String,_ payload:Data)->Data{
    var length=UInt32(payload.count+8).bigEndian
    return Data(name.utf8)+Data(bytes:&length,count:4)+payload
}
var icons=Data()
for (kind,name) in [("icp4","16x16"),("icp5","32x32"),("icp6","32x32@2x"),("ic07","128x128"),("ic08","256x256"),("ic09","512x512"),("ic10","512x512@2x"),("ic11","16x16@2x"),("ic12","32x32@2x"),("ic13","128x128@2x"),("ic14","256x256@2x")]{
    icons+=chunk(kind,try Data(contentsOf:out.appendingPathComponent("icon_"+name+".png")))
}
try chunk("icns",icons).write(to:URL(fileURLWithPath:CommandLine.arguments[2]))

// Use the system assembler to emit
// COFF relocations so that Go can place the resource section at link time.
func word(_ value:Int) -> Data {
    var n = UInt16(value).littleEndian
    return Data(bytes:&n,count:2)
}
func dword(_ value:Int) -> Data {
    var n = UInt32(value).littleEndian
    return Data(bytes:&n,count:4)
}
// Windows does not reserve the Dock padding used in the macOS icon.
// Render the vector afresh for each small taskbar, caption and shell size.
let sizes = [16,20,22,24,28,30,32,36,40,42,44,48,52,56,60,64,72,80,96,128,256]
image.cacheMode = .never
func windowsPNG(_ n: Int) -> Data {
    let bitmap = NSBitmapImageRep(bitmapDataPlanes:nil, pixelsWide:n, pixelsHigh:n,
        bitsPerSample:8, samplesPerPixel:4, hasAlpha:true, isPlanar:false,
        colorSpaceName:.deviceRGB, bytesPerRow:0, bitsPerPixel:0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep:bitmap)!
    NSGraphicsContext.current?.imageInterpolation = .high
    image.draw(in:NSRect(x:0,y:0,width:n,height:n))
    NSGraphicsContext.restoreGraphicsState()
    return bitmap.representation(using:.png,properties:[:])!
}
var group=word(0)+word(1)+word(sizes.count)
var ico=group
var pngs=Data()
var items:[(Int,Data)]=[]
for (index,size) in sizes.enumerated() {
    let png=windowsPNG(size)
    let dim=UInt8(size%256)
    let field=Data([dim,dim,0,0])+word(1)+word(32)+dword(png.count)
    group += field+word(index+1)
    ico += field+dword(6+sizes.count*16+pngs.count)
    pngs += png
    items.append((index+1,png))
}
try (ico+pngs).write(to:URL(fileURLWithPath:CommandLine.arguments[3]))
items.append((100,group))
items.append((101,try Data(contentsOf:URL(fileURLWithPath:"packaging/windows.manifest"))))
var asm = """
.section .rsrc,"dr"
rsbase:
.zero 14
.short 3
.long 3, icondir-rsbase+0x80000000
.long 14, groupdir-rsbase+0x80000000
.long 24, manifestdir-rsbase+0x80000000
icondir:
.zero 14
.short \(sizes.count)

"""
for id in 1...sizes.count {
    asm += ".long \(id), lang\(id)-rsbase+0x80000000\n"
}
asm += "groupdir:\n.zero 14\n.short 1\n.long 1, lang100-rsbase+0x80000000\n"
asm += "manifestdir:\n.zero 14\n.short 1\n.long 1, lang101-rsbase+0x80000000\n"
for (id,bytes) in items {
    asm += """
    .balign 4
    lang\(id):
    .zero 14
    .short 1
    .long 0, entry\(id)-rsbase
    entry\(id):
    .long rsbase@IMGREL+(payload\(id)-rsbase), \(bytes.count), 0, 0
    payload\(id):

    """
    try bytes.write(to:out.appendingPathComponent("icon\(id).bin"))
    asm += ".incbin \"icon\(id).bin\"\n"
}
try asm.write(to:out.appendingPathComponent("icons.s"),atomically:true,encoding:.utf8)
