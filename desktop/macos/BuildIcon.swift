// Render a vector icon at each macOS iconset size without an asset catalog.
import AppKit

func drawIcon(pixels: Int) -> Data {
    let bitmap = NSBitmapImageRep(
        bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels, bitsPerSample: 8,
        samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
        bytesPerRow: 0, bitsPerPixel: 0
    )!
    let c = NSGraphicsContext(bitmapImageRep: bitmap)!.cgContext
    c.scaleBy(x: CGFloat(pixels) / 1024, y: CGFloat(pixels) / 1024)

    let light = CGColor(red: 0.84, green: 0.96, blue: 0.57, alpha: 1)
    let top = CGColor(red: 0.12, green: 0.41, blue: 0.32, alpha: 1)
    let bottom = CGColor(red: 0.03, green: 0.16, blue: 0.14, alpha: 1)
    let shape = CGPath(roundedRect: CGRect(x: 96, y: 96, width: 832, height: 832),
                       cornerWidth: 188, cornerHeight: 188, transform: nil)
    c.saveGState()
    c.setShadow(offset: CGSize(width: 0, height: -12), blur: 20,
                color: CGColor(gray: 0, alpha: 0.25))
    c.addPath(shape)
    c.setFillColor(bottom)
    c.fillPath()
    c.restoreGState()
    c.addPath(shape)
    c.clip()
    let gradient = CGGradient(colorsSpace: CGColorSpaceCreateDeviceRGB(),
                              colors: [top, bottom] as CFArray, locations: [0, 1])!
    c.drawLinearGradient(gradient, start: CGPoint(x: 260, y: 930), end: CGPoint(x: 700, y: 95), options: [])

    let center = CGPoint(x: 512, y: 512)
    c.setLineCap(.round)
    c.setLineWidth(57)
    c.setStrokeColor(.white)
    c.addArc(center: center, radius: 300, startAngle: 1.35, endAngle: 6.00, clockwise: false)
    c.strokePath()
    c.setStrokeColor(light)
    c.addArc(center: center, radius: 300, startAngle: 0.11, endAngle: 0.96, clockwise: false)
    c.strokePath()

    c.setLineCap(.butt)
    c.setStrokeColor(.white)
    c.setLineWidth(48)
    c.move(to: CGPoint(x: 389, y: 633))
    c.addLine(to: CGPoint(x: 530, y: 633))
    c.addCurve(to: CGPoint(x: 530, y: 515), control1: CGPoint(x: 644, y: 633), control2: CGPoint(x: 644, y: 515))
    c.addLine(to: CGPoint(x: 449, y: 515))
    c.move(to: CGPoint(x: 530, y: 515))
    c.addCurve(to: CGPoint(x: 530, y: 391), control1: CGPoint(x: 664, y: 515), control2: CGPoint(x: 664, y: 391))
    c.addLine(to: CGPoint(x: 389, y: 391))
    c.move(to: CGPoint(x: 447, y: 633))
    c.addLine(to: CGPoint(x: 447, y: 391))
    c.strokePath()
    c.setLineWidth(35)
    for x in [474, 544] {
        for y in [330, 639] {
            c.move(to: CGPoint(x: x, y: y))
            c.addLine(to: CGPoint(x: x, y: y + 55))
        }
    }
    c.strokePath()
    return bitmap.representation(using: .png, properties: [:])!
}

let output = URL(fileURLWithPath: CommandLine.arguments[1])
for size in [16, 32, 128, 256, 512] {
    for scale in [1, 2] {
        let suffix = scale == 1 ? "" : "@2x"
        try drawIcon(pixels: size * scale)
            .write(to: output.appendingPathComponent("icon_\(size)x\(size)\(suffix).png"))
    }
}
