package app.syncsave.android

import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.provider.DocumentsContract
import app.syncsave.core.mobile.App
import app.syncsave.core.mobile.Mobile
import app.syncsave.core.mobile.Synced
import app.syncsave.saf.SafDocuments
import org.json.JSONArray
import org.json.JSONObject

private const val SHARED_STORAGE = "com.android.externalstorage.documents"

private fun <T> JSONArray.map(read: (JSONObject) -> T): List<T> = (0 until length()).map { read(getJSONObject(it)) }
private fun JSONArray.strings(): List<String> = (0 until length()).map(::getString)

/** An emulator of the catalogue. */
data class Emulator(
    val id: String,
    val name: String,
    /** Keys of its texts: which folder to choose, and what to do when it
     *  holds no save. */
    val guide: String,
    val empty: String,
    /** The package installed on this device, null when none is. */
    val installed: String?,
    /** Every package of it installed here: any of them may hold a game. */
    val packages: List<String>,
    /** Its screens that a game shows again only by being left, and those
     *  that hold a game. */
    val leftScreens: List<String>,
    val gameScreens: List<String>,
    /** Where the picker opens. */
    val start: Uri,
    /** Its games are recognised by the content of their ROM. */
    val namedByGame: Boolean,
)

data class Game(
    val system: String, val ref: String, val name: String, val status: String,
    val message: String, val args: Map<String, String>, val key: String, val paths: List<String>,
    /** One of the seven states, "" before the first synchronisation, and the
     *  keys that name it and explain it. */
    val state: String = "", val label: String = "", val why: String = "",
    /** A save received waits for the emulator to be closed. */
    val pending: Boolean = false,
    /** The last synchronisation wrote a save. */
    val arrived: Boolean = false,
)

data class Profile(val adapter: String, val id: String, val saves: Int)

/** What is known of the folders of an emulator the player linked. */
data class Linked(
    val id: String,
    /** False until the folders were read once. */
    val read: Boolean = false,
    /** The key of the failure: the access is lost, or the emulator gone. */
    val failure: String? = null,
    val gamesFolder: Boolean = false,
    val needsGames: Boolean = false,
    val profiles: List<Profile> = emptyList(),
    val games: List<Game> = emptyList(),
)

/** What the folders hold after an operation of the Core. */
class Reading(val emulators: List<Emulator>, val linked: List<Linked>, val problem: String?, val offline: Boolean = false)

/** The folders the player authorised: Android keeps the access, this keeps
 *  which one is whose, and the Core reads them. Nothing here is logged. */
class Folders(private val context: Context, private val closure: Closure) {
    private val prefs = context.getSharedPreferences("folders", Context.MODE_PRIVATE)
    private val open = HashMap<String, SafDocuments>()

    private fun key(app: String, role: String) = "$app.$role"
    private fun tree(app: String, role: String): Uri? = prefs.getString(key(app, role), null)?.let(Uri::parse)

    fun linked(app: String) = prefs.contains(key(app, Mobile.RoleSaves))
    fun any() = prefs.all.keys.any { it.endsWith("." + Mobile.RoleSaves) }

    fun emulators(core: App): List<Emulator> = JSONArray(core.emulators()).map { e ->
        val packages = e.getJSONArray("packages").strings()
        val here = packages.filter(::isInstalled)
        // Two of them installed: the one that was there when the folder was
        // chosen.
        val installed = prefs.getString(e.getString("id") + ".package", null)?.takeIf { it in here } ?: here.firstOrNull()
        Emulator(
            e.getString("id"), e.getString("name"), e.getString("guide"), e.getString("empty"), installed, here,
            e.getJSONArray("left_screens").strings(), e.getJSONArray("game_screens").strings(),
            start(e, installed ?: packages[0]), e.getBoolean("named_by_game"),
        )
    }

    private fun isInstalled(name: String) = runCatching { context.packageManager.getPackageInfo(name, 0) }.isSuccess

    private fun permissions(name: String): List<String> = runCatching {
        context.packageManager.getPackageInfo(name, PackageManager.GET_PERMISSIONS).requestedPermissions?.filterNotNull()
    }.getOrNull().orEmpty()

    /** The first place of the catalogue that this build of the emulator has. */
    private fun start(e: JSONObject, name: String): Uri {
        val asked = permissions(name)
        val s = e.getJSONArray("starts").map { it }.first { it.getString("permission").let { p -> p.isEmpty() || p in asked } }
        val storage = s.getString("storage")
        if (storage.isNotEmpty()) return storage(if (storage == ".") "" else storage)
        return DocumentsContract.buildRootUri(s.getString("authority").replace("{package}", name), s.getString("root").replace("{package}", name))
    }

    private fun storage(folder: String) = DocumentsContract.buildDocumentUri(SHARED_STORAGE, "primary:$folder")

    /** The picker of Android, open where the folder should be: the one
     *  chosen before, when it is in the shared storage. */
    fun picker(emulator: Emulator, role: String): Intent {
        val before = tree(emulator.id, role)?.takeIf { it.authority == SHARED_STORAGE }
        val start = when {
            before != null -> DocumentsContract.buildDocumentUri(SHARED_STORAGE, DocumentsContract.getTreeDocumentId(before))
            role == Mobile.RoleGames -> storage("")
            else -> emulator.start
        }
        return Intent(Intent.ACTION_OPEN_DOCUMENT_TREE).putExtra(DocumentsContract.EXTRA_INITIAL_URI, start)
    }

    /** Links the folder just chosen; returns the key of the refusal, null when
     *  linked. The folder linked before then stays. */
    fun choose(core: App, emulator: Emulator, role: String, uri: Uri): String? {
        // The saves are written there by the synchronisation; the games are
        // only read.
        val read = Intent.FLAG_GRANT_READ_URI_PERMISSION
        val flags = if (role == Mobile.RoleSaves) read or Intent.FLAG_GRANT_WRITE_URI_PERMISSION else read
        val resolver = context.contentResolver
        runCatching { resolver.takePersistableUriPermission(uri, flags) }
            .recoverCatching { resolver.takePersistableUriPermission(uri, read) }
            .onFailure { return Mobile.ProblemFolder }
        // The same folder again, after a lost access: the Core keeps what it
        // knows of its saves.
        if (tree(emulator.id, role) == uri) core.mount(emulator.id, role, documents(uri))
        val problem = core.choose(emulator.id, role, documents(uri))
        if (problem.isEmpty()) {
            val edit = prefs.edit().putString(key(emulator.id, role), uri.toString())
            if (role == Mobile.RoleSaves) edit.putString("${emulator.id}.package", emulator.installed)
            edit.commit()
        }
        forgetUnused()
        rest()
        return problem.ifEmpty { null }
    }

    /** Gives back to Android the accesses that serve nothing any more. */
    private fun forgetUnused() {
        val used = prefs.all.filterKeys { !it.endsWith(".package") }.values
        for (p in context.contentResolver.persistedUriPermissions) {
            if (p.uri.toString() in used) continue
            val flags = (if (p.isReadPermission) Intent.FLAG_GRANT_READ_URI_PERMISSION else 0) or
                (if (p.isWritePermission) Intent.FLAG_GRANT_WRITE_URI_PERMISSION else 0)
            runCatching { context.contentResolver.releasePersistableUriPermission(p.uri, flags) }
            open.remove(p.uri.toString())?.close()
        }
    }

    private fun documents(uri: Uri) = open.getOrPut(uri.toString()) { SafDocuments(context, uri) }

    /** Opens the emulator, on its own list of games; null when it is gone. */
    fun launcher(e: Emulator): Intent? = e.installed?.let { context.packageManager.getLaunchIntentForPackage(it) }

    /** Reads the folders linked again, and says what they hold. */
    fun scan(core: App) = read(core) { val r = it.scan(); Triple(r.linked, r.problem, false) }

    /** Runs a synchronisation of the Core. */
    fun sync(core: App, run: (App) -> Synced) = read(core) { val r = run(it); Triple(r.linked, r.problem, r.offline) }

    private fun read(core: App, run: (App) -> Triple<String, String, Boolean>): Reading {
        val emulators = emulators(core)
        // Before any access to a folder, which may wake its emulator.
        closure.read(emulators.filter { linked(it.id) })
        val given = context.contentResolver.persistedUriPermissions.filter { it.isReadPermission }.map { it.uri }.toSet()
        for (e in emulators) for (role in listOf(Mobile.RoleSaves, Mobile.RoleGames)) {
            core.mount(e.id, role, tree(e.id, role)?.takeIf { it in given }?.let(::documents))
        }
        val (json, problem, offline) = try {
            run(core)
        } finally {
            rest()
        }
        if (problem.isNotEmpty()) return Reading(emulators, emptyList(), problem, offline)
        val linked = JSONArray(json).map { l ->
            val id = l.getString("id")
            val known = prefs.getString("$id.package", null)
            val gone = known != null && emulators.none { it.id == id && it.installed != null }
            Linked(
                id, true,
                if (gone) "android.linked.gone" else if (l.getBoolean("unread")) "android.linked.lost" else null,
                l.getBoolean("games_folder"), l.getBoolean("needs_games"),
                l.getJSONArray("profiles").map { Profile(it.getString("adapter"), it.getString("id"), it.getInt("saves")) },
                l.getJSONArray("games").map { g ->
                    val args = g.optJSONObject("args")
                    Game(
                        g.getString("system"), g.getString("ref"), g.getString("name"), g.getString("status"), g.optString("message"),
                        args?.keys()?.asSequence()?.associateWith(args::getString).orEmpty(), g.optString("key"),
                        g.optJSONArray("paths")?.strings().orEmpty(),
                        g.optString("state"), g.optString("label"), g.optString("why"), g.optBoolean("pending"), g.optBoolean("arrived"),
                    )
                }.sortedWith(compareBy({ ORDER.indexOf(it.status) }, { it.name.lowercase() })),
            )
        }
        return Reading(emulators, linked, null, offline)
    }

    /** Lets the providers go: holding one keeps its emulator alive. */
    private fun rest() = open.values.forEach { it.close() }

    private companion object {
        /** What asks for the player comes first. */
        val ORDER = listOf("confirm", "blocked", "known", "ignored")
    }
}
