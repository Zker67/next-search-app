package dev.mygo

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Message
import android.os.Process
import android.webkit.ConsoleMessage
import android.webkit.GeolocationPermissions
import android.webkit.PermissionRequest
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebView
import android.widget.Toast
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts.PickMultipleVisualMedia
import androidx.activity.result.contract.ActivityResultContracts.PickVisualMedia
import org.json.JSONObject

class ImagePickerPlugin : MyGoPlugin {
    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        if (method != "attach") return reply.failure(PluginFailure("NoMethod", method))
        val web = (HostImpl.windows[args.getLong("window")] as? WebWindow)?.web
            ?: return reply.failure(PluginFailure("MissingWindow"))
        val origin = args.getString("origin")
        if (web.isAt(origin)) {
            val chrome = web.webChromeClient ?: return reply.failure(PluginFailure("MissingChromeClient"))
            if (chrome !is ImagePickerChrome) web.webChromeClient = ImagePickerChrome(chrome, origin)
            web.evaluateJavascript("window.__NEXT_SEARCH_MULTI_IMAGE__ = true", null)
        }
        reply.success(null)
    }
}

private fun WebView.isAt(origin: String): Boolean {
    val page = Uri.parse(url ?: return false)
    return "${page.scheme}://${page.encodedAuthority}" == origin
}

// Delegate every other override of WebWindow.Chrome in MyGo beta.15, including
// its permission checks and external link handling.
private class ImagePickerChrome(private val host: WebChromeClient, private val origin: String) : WebChromeClient() {
    override fun onReceivedTitle(view: WebView, title: String?) = host.onReceivedTitle(view, title)
    override fun onConsoleMessage(message: ConsoleMessage) = host.onConsoleMessage(message)
    override fun onCreateWindow(view: WebView, dialog: Boolean, gesture: Boolean, msg: Message) =
        host.onCreateWindow(view, dialog, gesture, msg)
    override fun onCloseWindow(window: WebView) = host.onCloseWindow(window)
    override fun onPermissionRequest(request: PermissionRequest) = host.onPermissionRequest(request)
    override fun onGeolocationPermissionsShowPrompt(origin: String, callback: GeolocationPermissions.Callback) =
        host.onGeolocationPermissionsShowPrompt(origin, callback)

    private var pending: ValueCallback<Array<Uri>>? = null

    override fun onShowFileChooser(view: WebView, callback: ValueCallback<Array<Uri>>, params: FileChooserParams): Boolean {
        if (!view.isAt(origin)) return false
        if (params.mode != FileChooserParams.MODE_OPEN_MULTIPLE ||
            params.acceptTypes.isEmpty() || params.acceptTypes.any { !it.startsWith("image/") }
        ) return host.onShowFileChooser(view, callback, params)

        pending?.onReceiveValue(null)
        pending = callback
        val context = PluginHost.context
        try {
            val request = PickVisualMediaRequest.Builder()
                .setMediaType(PickVisualMedia.ImageOnly)
                .setOrderedSelection(true)
                .build()
            val intent = PickMultipleVisualMedia(MAX_IMAGES).createIntent(context, request)
            PluginHost.startForResult(intent) { code, data ->
                if (pending !== callback) return@startForResult
                pending = null
                if (code != Activity.RESULT_OK || !view.isAt(origin)) {
                    callback.onReceiveValue(null)
                    return@startForResult
                }
                val images = runCatching {
                    val clip = data?.clipData
                    selectedImages(data?.data, clip?.itemCount ?: 0, { clip!!.getItemAt(it).uri }) { uri ->
                        context.canReadPhoto(uri)
                    }
                }.getOrElse { emptyList() }
                if (images.isEmpty()) {
                    Toast.makeText(context, "未能读取所选图片，请重新选择", Toast.LENGTH_SHORT).show()
                }
                callback.onReceiveValue(if (images.isEmpty()) null else images.toTypedArray())
            }
        } catch (_: RuntimeException) {
            pending = null
            callback.onReceiveValue(null)
            Toast.makeText(context, "无法打开系统相册，请稍后重试", Toast.LENGTH_SHORT).show()
        }
        return true
    }
}

private fun Context.canReadPhoto(uri: Uri): Boolean {
    val provider = uri.authority?.substringAfterLast('@') ?: return false
    if (uri.scheme != "content" || provider.isBlank() || provider.startsWith("$packageName.")) return false
    return checkUriPermission(uri, Process.myPid(), Process.myUid(), Intent.FLAG_GRANT_READ_URI_PERMISSION) ==
        PackageManager.PERMISSION_GRANTED
}
