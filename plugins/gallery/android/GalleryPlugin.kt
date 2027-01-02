package dev.mygo

import android.content.ContentValues
import android.graphics.BitmapFactory
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.provider.MediaStore.MediaColumns
import org.json.JSONObject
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
                    } catch (_: SecurityException) {
                        reply.failure(PluginFailure("GalleryPermission"))
                    } catch (_: Exception) {
                        reply.failure(PluginFailure("GalleryWrite"))
                    }
                }
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }

    @android.annotation.TargetApi(Build.VERSION_CODES.Q)
    private fun save(file: String, name: String) {
        val context = PluginHost.context
        val source = try {
            gallerySource(context.cacheDir, file)
        } catch (_: Exception) {
            throw PluginFailure("GalleryCache")
        }
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeFile(source.path, bounds)
        val ext = imageExtension(bounds.outMimeType, bounds.outWidth, bounds.outHeight)
            ?: throw PluginFailure("GalleryFormat")

        val resolver = context.contentResolver
        val collection = MediaStore.Images.Media.getContentUri(MediaStore.VOLUME_EXTERNAL_PRIMARY)
        val values = ContentValues().apply {
            put(MediaColumns.DISPLAY_NAME, galleryDisplayName(name, source, ext))
            put(MediaColumns.MIME_TYPE, bounds.outMimeType)
            put(MediaColumns.RELATIVE_PATH, "${Environment.DIRECTORY_PICTURES}/Next Search/")
            put(MediaColumns.IS_PENDING, 1)
        }
        val uri = checkNotNull(resolver.insert(collection, values))
        writePendingImage(
            source,
            open = { resolver.openOutputStream(uri) },
            publish = {
                val ready = ContentValues().apply { put(MediaColumns.IS_PENDING, 0) }
                if (resolver.update(uri, ready, null, null) != 1) throw PluginFailure("GalleryPublish")
            },
            discard = { resolver.delete(uri, null, null) },
        )
    }
}
