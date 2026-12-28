package app.syncsave.android

import android.content.Context
import android.os.LocaleList
import app.syncsave.core.mobile.Mobile
import org.json.JSONObject

/** The messages of the common catalogue (AD-22), in the language the player
 *  chose, else the first one of the system that SyncSave speaks. */
class Texts(context: Context) {
    private val prefs = context.getSharedPreferences("settings", Context.MODE_PRIVATE)
    private val languages = Mobile.languages().split(",")
    private val loaded = HashMap<String, JSONObject>()

    var language: String
        get() = prefs.getString("language", null)?.takeIf { it in languages } ?: ofSystem()
        set(value) = prefs.edit().putString("language", value).apply()

    private fun ofSystem(): String {
        val system = LocaleList.getDefault()
        return (0 until system.size()).map { system[it].language }.firstOrNull { it in languages } ?: languages.first()
    }

    fun next(): String = languages[(languages.indexOf(language) + 1) % languages.size]

    /** The message of a key, its arguments given as name to value. */
    operator fun get(key: String, vararg args: Pair<String, Any>): String {
        val messages = loaded.getOrPut(language) { JSONObject(Mobile.messages(language)) }
        return args.fold(messages.optString(key, key)) { text, (name, value) -> text.replace("{$name}", "$value") }
    }
}
