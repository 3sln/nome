package com._3sln.nome;

/**
 * A backend's state for one render or scene (docs/raster-backend.md): opened
 * at the render's first raster unit, closed when it ends. A thrown exception
 * fails the render with a {@link NomeException} named
 * {@code raster-backend-failed}.
 */
public interface RasterSession extends AutoCloseable {
    /** Gives the session a resource; each id is defined once a session, before the first unit that names it. */
    void define(RasterResource resource) throws Exception;

    /**
     * Draws the unit into {@code dst}: {@code width * height * 4} samples in
     * the unit's format (16-bit samples little-endian), rows top to bottom.
     * With a damage hint {@code dst} holds the previous frame's pixels and
     * only the regions need drawing; otherwise it is zeroed.
     */
    void render(RasterUnit unit, byte[] dst) throws Exception;

    /** One sentence a unit: which rasteriser drew it and why. */
    default void notice(String note) {}

    /** Releases the session; nothing is called on it after. */
    @Override
    default void close() throws Exception {}
}
