package dev.mygo

import java.io.ByteArrayOutputStream
import java.io.File
import java.io.IOException

fun main() {
    for (format in listOf("png", "webp", "avif", "gif")) {
        check(imageExtension("image/$format", 1, 1) == format)
    }
    check(imageExtension("image/jpeg", 1, 1) == "jpg")
    check(imageExtension("image/gif", 0, 1) == null)
    check(imageExtension("image/png", 1, -1) == null)
    check(imageExtension(null, 1, 1) == null)
    check(imageExtension("application/pdf", 1, 1) == null)
    check(imageExtension("image/svg+xml", 1, 1) == null)

    val source = File.createTempFile("gallery-", ".tmp")
    try {
        val bytes = ByteArray(32769) { it.toByte() }
        source.writeBytes(bytes)
        val output = object : ByteArrayOutputStream() {
            var closed = false
            override fun close() { closed = true }
        }
        var published = false
        var discarded = false
        writePendingImage(source, { output }, {
            check(output.closed && output.toByteArray().contentEquals(bytes))
            published = true
            1
        }, { discarded = true })
        check(published && !discarded)

        for (failure in listOf("open", "write", "close", "publish")) {
            published = false
            discarded = false
            val failing = object : ByteArrayOutputStream() {
                override fun write(b: ByteArray, off: Int, len: Int) {
                    if (failure == "write") throw IOException()
                    super.write(b, off, len)
                }

                override fun close() {
                    if (failure == "close") throw IOException()
                }
            }
            val result = runCatching {
                writePendingImage(source, { if (failure == "open") null else failing }, {
                    published = true
                    0
                }, { discarded = true })
            }
            check(result.isFailure && discarded && published == (failure == "publish"))
        }
    } finally {
        source.delete()
    }
}
