package dev.mygo

import android.os.Build
import android.provider.Settings
import org.json.JSONObject

class DeviceInfoPlugin : MyGoPlugin {
    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        when (method) {
            // The name in the phone's settings, as "一加 13"; Build.MODEL is a code, as "PJZ110".
            "name" -> {
                val name = Settings.Global.getString(PluginHost.context.contentResolver, Settings.Global.DEVICE_NAME)
                reply.success(name?.takeIf { it.isNotBlank() } ?: "${Build.MANUFACTURER} ${Build.MODEL}")
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }
}
