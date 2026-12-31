package com._3sln.nome;

/**
 * The pixel format a raster unit is drawn and answered in (VT-102):
 * {@code sample} {@code "u8"}, {@code "u16"} or {@code "f16"};
 * {@code alpha} {@code "premultiplied"} or {@code "straight"};
 * {@code primaries} {@code "srgb"}, {@code "display-p3"} or {@code "rec2020"};
 * {@code transfer} {@code "srgb"}, {@code "bt709"}, {@code "pq"},
 * {@code "hlg"} or {@code "linear"}; {@code referenceWhite} in nits;
 * {@code compositing} {@code "srgb"} or {@code "linear"}, the space blends
 * and filters work in.
 */
public final class RasterFrameFormat {
    public final String sample, alpha, primaries, transfer, compositing;
    public final int referenceWhite;

    public RasterFrameFormat(String sample, String alpha, String primaries, String transfer, int referenceWhite, String compositing) {
        this.sample = sample; this.alpha = alpha; this.primaries = primaries;
        this.transfer = transfer; this.referenceWhite = referenceWhite; this.compositing = compositing;
    }
}
