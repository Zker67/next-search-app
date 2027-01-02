package dev.mygo

import java.io.File
import java.io.OutputStream

internal fun imageExtension(mime: String?, width: Int, height: Int): String? {
    if (width <= 0 || height <= 0) return null
    return when (mime) {
        "image/png" -> "png"
        "image/jpeg" -> "jpg"
        "image/webp" -> "webp"
        "image/gif" -> "gif"
        "image/avif" -> "avif"
        else -> null
    }
}

// Copy the original bytes so transparency and animation survive. Only make
// the row visible after the stream closes successfully.
internal fun writePendingImage(
    source: File,
    open: () -> OutputStream?,
    publish: () -> Int,
    discard: () -> Unit,
) {
    try {
        checkNotNull(open()).use { output ->
            source.inputStream().use { input -> check(input.copyTo(output) == source.length()) }
        }
        check(publish() == 1)
    } catch (e: Exception) {
        runCatching { discard() }
        throw e
    }
}
