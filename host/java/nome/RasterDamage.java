package com._3sln.nome;

import java.util.List;

/**
 * A frame's changed-region hint (VT-105): the frame identified by
 * {@code previous} was the last one drawn on the unit's surface, and every
 * pixel outside {@code regions} (at most eight) is the same in this frame.
 */
public final class RasterDamage {
    public final long previous;
    public final List<RasterRect> regions;

    public RasterDamage(long previous, List<RasterRect> regions) {
        this.previous = previous;
        this.regions = List.copyOf(regions);
    }
}
