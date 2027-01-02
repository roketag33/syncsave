package app.syncsave.android

import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.ParcelFileDescriptor
import android.os.storage.StorageManager
import android.provider.DocumentsContract
import app.syncsave.core.mobile.App
import app.syncsave.core.mobile.Mobile
import app.syncsave.core.mobile.Profiles
import app.syncsave.core.mobile.Synced
import app.syncsave.saf.SafDocuments
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.time.Instant

private const val SHARED_STORAGE = "com.android.externalstorage.documents"

private fun <T> JSONArray.map(read: (JSONObject) -> T): List<T> = (0 until length()).map { read(getJSONObject(it)) }
private fun JSONArray.strings(): List<String> = (0 until length()).map(::getString)

/** Where the picker of Android opens; folder is the name of the folder of the
 *  games when it was found, which the player only has to accept. */
data class Start(val uri: Uri, val folder: String? = null)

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
    /** Where the picker opens for its saves, and for its games. */
    val start: Start,
    val games: Start,
    /** Its games are recognised by the content of their ROM. */
    val namedByGame: Boolean,
)

/** A progress of a game (AD-25); its name is "" until the player gives one. */
data class Playthrough(
    val id: String, val name: String, val active: Boolean, val started: Boolean,
    /** When the Service received its last save, in milliseconds since 1970, 0
     *  when unknown; the device that sent it, and whether it is this one. */
    val saved: Long = 0, val device: String = "", val here: Boolean = false,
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
    /** The names the Core knows it by, for its playthroughs; title is "" while
     *  the game is not followed. */
    val adapter: String = "", val title: String = "",
    val playthroughs: List<Playthrough> = emptyList(),
    /** The id of the one the folder of this emulator holds now, "" when it is
     *  none of them. */
    val holds: String = "",
    /** SyncSave knows the file of this game, for an emulator that can be told
     *  to open it. */
    val opens: Boolean = false,
)

/** A version of a game in conflict: what the player recognises it by. */
data class Side(
    val version: String, val here: Boolean, val device: String,
    /** In milliseconds, 0 when unknown. */
    val played: Long, val received: Long,
)

/** Who plays on this console; the name is "" for the main one until the player
 *  gives it one. */
data class Player(
    val id: String, val name: String,
    /** Its place in the account, which gives its cape the same colour on every
     *  device, whatever is renamed or removed. */
    val rank: Int = 0,
)

fun sides(json: String) = JSONArray(json).map {
    Side(it.getString("version"), it.getBoolean("here"), it.getString("device"), it.getLong("played"), it.getLong("received"))
}

fun players(json: String) = JSONArray(json).map { Player(it.getString("id"), it.optString("name"), it.optInt("rank")) }

/** The pictures of the games, by system and title. */
fun imagesOf(json: String): Map<String, Images> = JSONArray(json).map { it }.associate {
    "${it.getString("system")}/${it.getString("title")}" to Images(it.optString("cover"), it.optString("icon"), it.optString("source"), it.optBoolean("coming"))
}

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
class Reading(
    val emulators: List<Emulator>, val linked: List<Linked>, val problem: String?, val offline: Boolean = false,
    /** Why the save chosen is not in place, "" when it is (Mobile.Refused...). */
    val refused: String = "",
    /** Who may play, as last read. */
    val people: Profiles? = null,
)

/** The raw answer of an operation of the Core. */
private class Answer(val linked: String, val problem: String, val offline: Boolean = false, val refused: String = "")

/** The folders the player authorised: Android keeps the access, this keeps
 *  which one is whose, and the Core reads them. Nothing here is logged. */
class Folders(private val context: Context, private val closure: Closure) {
    private val prefs = context.getSharedPreferences("folders", Context.MODE_PRIVATE)
    private val open = HashMap<String, SafDocuments>()

    /** Which emulators had nothing left to send or receive after the last
     *  synchronisation, and how many runs left them aside since. */
    private val rest = context.getSharedPreferences("background", Context.MODE_PRIVATE)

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
        val games = gamesFolder(e.getJSONArray("systems").strings())
        Emulator(
            e.getString("id"), e.getString("name"), e.getString("guide"), e.getString("empty"), installed, here,
            e.getJSONArray("left_screens").strings(), e.getJSONArray("game_screens").strings(),
            start(e, installed ?: packages[0], games), games, e.getBoolean("named_by_game"),
        )
    }

    private fun isInstalled(name: String) = runCatching { context.packageManager.getPackageInfo(name, 0) }.isSuccess

    private fun permissions(name: String): List<String> = runCatching {
        context.packageManager.getPackageInfo(name, PackageManager.GET_PERMISSIONS).requestedPermissions?.filterNotNull()
    }.getOrNull().orEmpty()

    /** The first place of the catalogue that this build of the emulator has;
     *  the top of the storage is no answer: the folder of the games is. */
    private fun start(e: JSONObject, name: String, games: Start): Start {
        val asked = permissions(name)
        val s = e.getJSONArray("starts").map { it }.first { it.getString("permission").let { p -> p.isEmpty() || p in asked } }
        val storage = s.getString("storage")
        if (storage == ".") return games
        if (storage.isNotEmpty()) return Start(storage("primary", storage))
        return Start(DocumentsContract.buildRootUri(s.getString("authority").replace("{package}", name), s.getString("root").replace("{package}", name)))
    }

    private fun storage(volume: String, folder: String) = DocumentsContract.buildDocumentUri(SHARED_STORAGE, "$volume:$folder")

    /** The usual place of the games of an emulator, on the console or on its SD
     *  card: the folder of its system, else the one of every game, else the top
     *  of the storage, which Android refuses to give. Android tells which
     *  folders exist without any permission; nothing in them is read. */
    private fun gamesFolder(systems: List<String>): Start {
        val volumes = context.getSystemService(StorageManager::class.java).storageVolumes
            .mapNotNull { v -> v.directory?.let { (if (v.isPrimary) "primary" else v.uuid ?: return@let null) to it } }
            .sortedBy { it.first != "primary" }
        val bases = volumes.flatMap { (volume, top) -> GAMES.mapNotNull { base -> find(top, base)?.let { Triple(volume, top, it) } } }
        // An emulator of many systems needs the folder above all of theirs.
        val names = systems.singleOrNull()?.let { SYSTEMS[it] ?: listOf(it) }.orEmpty()
        for ((volume, top, base) in bases) for (name in names) {
            val at = find(File(top, base), name) ?: continue
            return Start(storage(volume, "$base/$at"), at)
        }
        return bases.firstOrNull()?.let { (volume, _, base) -> Start(storage(volume, base)) } ?: Start(storage("primary", ""))
    }

    /** The path under top as its folders are really named: Android tells them
     *  apart by their case, not the storage. Null when there is none. */
    private fun find(top: File, path: String): String? {
        val found = mutableListOf<String>()
        for (part in path.split('/')) {
            val above = File(top, found.joinToString("/"))
            val name = above.list()?.firstOrNull { it.equals(part, ignoreCase = true) } ?: part
            if (!File(above, name).isDirectory) return null
            found += name
        }
        return found.joinToString("/")
    }

    /** The one chosen before, when it is in the shared storage. */
    private fun before(emulator: Emulator, role: String) = tree(emulator.id, role)?.takeIf { it.authority == SHARED_STORAGE }

    /** The last folder refused: the picker does not open on it again. */
    @Volatile private var refused: Uri? = null

    private fun start(emulator: Emulator, role: String): Start {
        val start = if (role == Mobile.RoleGames) emulator.games else emulator.start
        val useless = start.folder != null && refused?.let { DocumentsContract.getTreeDocumentId(it) == DocumentsContract.getDocumentId(start.uri) } == true
        return if (useless) Start(storage("primary", "")) else start
    }

    /** The folder found where the picker opens, null when the player has to
     *  look for it. */
    fun found(emulator: Emulator, role: String) = if (before(emulator, role) == null) start(emulator, role).folder else null

    /** The picker of Android, open where the folder should be. */
    fun picker(emulator: Emulator, role: String): Intent {
        val start = before(emulator, role)?.let { DocumentsContract.buildDocumentUri(SHARED_STORAGE, DocumentsContract.getTreeDocumentId(it)) }
            ?: start(emulator, role).uri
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
        refused = uri.takeIf { problem.isNotEmpty() }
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

    /** The file of a game, for its emulator to open it; null when it is not
     *  known for sure. Its path is not deduced from its address, which an SD
     *  card or another provider writes their own way: the file is opened, and
     *  the kernel names it, as melonDS does for its own list. */
    fun ready(core: App, app: String, adapter: String, title: String): Ready? = runCatching {
        val game = core.opening(app, adapter, title)
        val tree = game.role.takeIf { game.file.isNotEmpty() }?.let { tree(app, it) } ?: return null
        val ready = try {
            Ready.of(ParcelFileDescriptor.adoptFd(documents(tree).openRead(game.file)), game.core)
        } finally {
            rest()
        }
        // A pipe of the provider, or a file deleted meanwhile, has another name.
        val named = ready.path.startsWith("/") && File(ready.path).name == File(game.file).name
        if (!named) ready.file?.close()
        ready.takeIf { named }
    }.getOrNull()

    /** Reads the folders linked again, and says what they hold. */
    fun scan(core: App) = read(core) { val r = it.scan(); Answer(r.linked, r.problem) }

    /** Runs a synchronisation of the Core. */
    fun sync(core: App, run: (App) -> Synced) = read(core) { val r = run(it); Answer(r.linked, r.problem, r.offline, r.refused) }

    /** The emulator was just opened from here: it is to be read, even stopped
     *  since. */
    fun opened(app: String) = rest.edit().remove(app).apply()

    /** Synchronises without the interface (story 10.5). */
    fun background(core: App): Reading {
        // A folder whose access is lost stays as it was too: the interface says
        // it.
        val given = given()
        val aside = emulators(core).filter { sleeps(it) || tree(it.id, Mobile.RoleSaves) !in given }.map { it.id }.toSet()
        closure.background = true
        try {
            return read(core, aside) { val r = it.background(aside.joinToString(",")); Answer(r.linked, r.problem, r.offline) }
        } finally {
            closure.background = false
        }
    }

    private fun given() = context.contentResolver.persistedUriPermissions.filter { it.isReadPermission }.map { it.uri }.toSet()

    /** Whether to leave alone an emulator that serves its own folder: reading
     *  it would start its process. Android stopped it and nothing waited there.
     *  A game played then stopped by hand in between shows nowhere: the folder
     *  is read once a day all the same. */
    private fun sleeps(e: Emulator): Boolean {
        val tree = tree(e.id, Mobile.RoleSaves) ?: return false
        return tree.authority != SHARED_STORAGE && closure.isAtRest(e) && rest.getInt(e.id, ASIDE_AT_MOST) < ASIDE_AT_MOST
    }

    private fun note(linked: List<Linked>, aside: Set<String>, offline: Boolean) {
        val edit = rest.edit()
        for (l in linked) {
            val quiet = !offline && l.failure == null && l.profiles.isEmpty() && l.games.all { it.state == "" || it.state == "up_to_date" }
            if (l.id in aside && rest.contains(l.id)) edit.putInt(l.id, rest.getInt(l.id, 0) + 1) else if (quiet) edit.putInt(l.id, 0) else edit.remove(l.id)
        }
        edit.commit()
    }

    private fun read(core: App, aside: Set<String> = emptySet(), run: (App) -> Answer): Reading {
        val emulators = emulators(core)
        // Before any access to a folder, which may wake its emulator.
        closure.read(emulators.filter { linked(it.id) })
        val given = given()
        for (e in emulators) for (role in listOf(Mobile.RoleSaves, Mobile.RoleGames)) {
            core.mount(e.id, role, tree(e.id, role)?.takeIf { it in given && e.id !in aside }?.let(::documents))
        }
        val answer = try {
            run(core)
        } finally {
            rest()
        }
        val people = runCatching { core.profiles() }.getOrNull()
        if (answer.problem.isNotEmpty()) return Reading(emulators, emptyList(), answer.problem, answer.offline, people = people)
        val edit = prefs.edit()
        val linked = JSONArray(answer.linked).map { l ->
            if (l.getString("id") !in aside) edit.putString(LAST + l.getString("id"), l.toString())
            parse(l, emulators)
        }
        edit.commit()
        note(linked, aside, answer.offline)
        return Reading(emulators, linked.filter { it.id !in aside }, null, answer.offline, answer.refused, people)
    }

    /** What the last reading found, for the list to show at once when SyncSave
     *  opens: nothing is decided on it. */
    fun last(emulators: List<Emulator>): List<Linked> = emulators.filter { linked(it.id) }.map { e ->
        prefs.getString(LAST + e.id, null)
            ?.let { runCatching { parse(JSONObject(it), emulators) }.getOrNull() }
            ?.let { l -> l.copy(read = false, games = l.games.map { it.copy(arrived = false) }) } ?: Linked(e.id)
    }

    /** Another account may come: the names of these games are not its own. */
    fun forgetLast() = prefs.edit().apply { prefs.all.keys.filter { it.startsWith(LAST) }.forEach(::remove) }.apply()

    private fun parse(l: JSONObject, emulators: List<Emulator>): Linked {
        val id = l.getString("id")
        val known = prefs.getString("$id.package", null)
        val gone = known != null && emulators.none { it.id == id && it.installed != null }
        return Linked(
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
                    g.optString("adapter"), g.optString("title"),
                    g.optJSONArray("playthroughs")?.map {
                        Playthrough(
                            it.getString("id"), it.optString("name"), it.getBoolean("active"), it.getBoolean("started"),
                            runCatching { Instant.parse(it.getString("last_saved_at")).toEpochMilli() }.getOrDefault(0),
                            it.optString("last_device_name"), it.optBoolean("last_on_this_device"),
                        )
                    }.orEmpty(),
                    g.optString("holds"), g.optBoolean("opens"),
                )
            }.sortedWith(compareBy({ ORDER.indexOf(it.status) }, { it.name.lowercase() })),
        )
    }

    /** Lets the providers go: holding one keeps its emulator alive. */
    fun rest() = open.values.forEach { it.close() }

    private companion object {
        /** Where the last reading of an emulator is kept. */
        const val LAST = "last."

        /** What asks for the player comes first. */
        val ORDER = listOf("confirm", "blocked", "known", "ignored")

        /** The runs of a day, one every quarter of an hour. */
        const val ASIDE_AT_MOST = 96

        /** The usual folders of the games, whatever their case, and those of
         *  a system when it is not its name in the catalogue. */
        val GAMES = listOf("ROMs", "Games", "Emulation/roms")
        val SYSTEMS = mapOf("nds" to listOf("nds", "ds"))
    }
}
