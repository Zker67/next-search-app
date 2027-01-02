package dev.mygo

import java.io.ByteArrayOutputStream
import java.io.File
import java.io.IOException

fun main(args: Array<String>) {
    if (args.isNotEmpty()) {
        // The Go test keeps the real temporary image alive until this returns.
        val source = gallerySource(File(args[0]), args[1])
        val out = File(args[2])
        writePendingImage(source, { out.outputStream() }, {}, { out.delete() })
        return
    }
    for (format in listOf("png", "webp", "avif", "gif")) {
        check(imageExtension("image/$format", 1, 1) == format)
    }
    check(imageExtension("image/jpeg", 1, 1) == "jpg")
    check(imageExtension("image/gif", 0, 1) == null)
    check(imageExtension("image/png", 1, -1) == null)
    check(imageExtension(null, 1, 1) == null)
    check(imageExtension("application/pdf", 1, 1) == null)
    check(imageExtension("image/svg+xml", 1, 1) == null)

    val root = kotlin.io.path.createTempDirectory("gallery-check").toFile()
    try {
        val cache = root.resolve("cache")
        val appDir = cache.resolve("next-search").apply { mkdirs() }
        val file = appDir.resolve("gallery-123456").apply { writeText("image") }
        val sibling = root.resolve("cache-other").apply { mkdirs() }.resolve(file.name).apply { writeText("other") }
        val empty = appDir.resolve("gallery-123").apply { createNewFile() }
        val unrelated = appDir.resolve("private").apply { writeText("other") }
        check(gallerySource(cache, file.path) == file.canonicalFile)
        for (path in listOf(file.name, cache.resolve(file.name).path, sibling.path, empty.path,
                unrelated.path, cache.resolve("../cache-other/${file.name}").path)) {
            check(runCatching { gallerySource(cache, path) }.isFailure)
        }
        val names = (1..64).map { galleryDisplayName("next-search", appDir.resolve("gallery-$it"), "webp") }
        check(names.toSet().size == 64 && names.all { it.endsWith(".webp") })
    } finally {
        root.deleteRecursively()
    }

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
                    throw IOException("publish failed")
                }, { discarded = true })
            }
            check(result.isFailure && discarded && published == (failure == "publish"))
        }
    } finally {
        source.delete()
    }
}
