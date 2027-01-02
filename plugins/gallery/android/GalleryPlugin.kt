package dev.mygo

import android.content.ContentValues
import android.graphics.BitmapFactory
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.provider.MediaStore.MediaColumns
import org.json.JSONObject
import java.io.File
import java.util.concurrent.Executors

class GalleryPlugin : MyGoPlugin {
    private val writer = Executors.newSingleThreadExecutor()

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        val supported = Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q
        when (method) {
            "available" -> reply.success(supported)
            "save" -> {
                if (!supported) return reply.failure(PluginFailure("Unsupported", "Requires Android 10"))
                val file = args.getString("file")
                val name = args.getString("name")
                writer.execute {
                    try {
                        save(file, name)
                        reply.success(null)
                    } catch (e: PluginFailure) {
                        reply.failure(e)
                    } catch (_: Exception) {
                        reply.failure(PluginFailure("GalleryWrite", "Could not save the image"))
                    }
                }
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }

    @android.annotation.TargetApi(Build.VERSION_CODES.Q)
    private fun save(file: String, name: String) {
        val context = PluginHost.context
        require(file.startsWith("gallery-") && File(file).name == file)
        val source = File(context.cacheDir, file)
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeFile(source.path, bounds)
        val ext = imageExtension(bounds.outMimeType, bounds.outWidth, bounds.outHeight)
            ?: throw PluginFailure("InvalidImage", "Invalid or unsupported image")

        val resolver = context.contentResolver
        val collection = MediaStore.Images.Media.getContentUri(MediaStore.VOLUME_EXTERNAL_PRIMARY)
        val values = ContentValues().apply {
            put(MediaColumns.DISPLAY_NAME, "$name.$ext")
            put(MediaColumns.MIME_TYPE, bounds.outMimeType)
            put(MediaColumns.RELATIVE_PATH, "${Environment.DIRECTORY_PICTURES}/Next Search/")
            put(MediaColumns.IS_PENDING, 1)
        }
        val uri = checkNotNull(resolver.insert(collection, values))
        writePendingImage(
            source,
            open = { resolver.openOutputStream(uri) },
            publish = { resolver.update(uri, ContentValues().apply { put(MediaColumns.IS_PENDING, 0) }, null, null) },
            discard = { resolver.delete(uri, null, null) },
        )
    }
}
