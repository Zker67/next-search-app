package dev.mygo

import java.io.File
import java.io.OutputStream

// Only accept temporary files created by the bridge under this app's cache.
internal fun gallerySource(cache: File, path: String): File {
    val file = File(path)
    require(file.isAbsolute)
    val source = file.canonicalFile
    require(source.startsWith(cache.canonicalFile) && source.name.matches(Regex("gallery-[0-9]+")))
    require(source.isFile && source.length() > 0)
    return source
}

internal fun galleryDisplayName(name: String, source: File, ext: String): String {
    // Many unrelated images arrive with the same default filename.
    return "$name-${source.name.removePrefix("gallery-")}.$ext"
}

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
    publish: () -> Unit,
    discard: () -> Unit,
) {
    try {
        checkNotNull(open()).use { output ->
            source.inputStream().use { input -> check(input.copyTo(output) == source.length()) }
        }
        publish()
    } catch (e: Exception) {
        runCatching { discard() }
        throw e
    }
}
