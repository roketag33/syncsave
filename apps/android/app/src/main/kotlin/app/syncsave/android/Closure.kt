package app.syncsave.android

import android.app.AppOpsManager
import android.app.usage.UsageEvents
import android.app.usage.UsageStatsManager
import android.content.Context
import android.content.pm.ApplicationInfo
import android.os.Process
import app.syncsave.core.mobile.Emulators
import app.syncsave.core.mobile.Mobile

/** What proves that an emulator is closed (E10-REQ-37, AD-07). A proof is
 *  either the stopped flag of Android, or, with the usage access the player
 *  may give, the screens the emulator showed since the console started. No
 *  proof means open.
 *
 *  A proof holds while SyncSave stays on top: nobody can open the emulator
 *  without taking its place. It falls as soon as SyncSave is not on top any
 *  more, even beside another application. Reading the folder of an emulator
 *  that serves it wakes its process, which clears the stopped flag: the proofs
 *  are read before the folders. */
class Closure(private val context: Context) : Emulators {
    private var top = false
    private var emulators = emptyMap<String, Emulator>()
    private val proven = HashMap<String, Long>()

    /** SyncSave runs without its interface: anybody may open an emulator at any
     *  moment, so the only proof is the stopped flag, read each time. */
    @Volatile var background = false

    @Synchronized
    fun top(isTop: Boolean) {
        top = isTop
        if (!isTop) proven.clear()
    }

    /** Reads the proofs, before the first access to the folders. */
    @Synchronized
    fun read(all: List<Emulator>) {
        emulators = all.associateBy { it.id }
        if (top) for (e in all) for (name in e.packages) prove(e, name)
    }

    /** Asked by the Core, again just before it puts a save in place. */
    @Synchronized
    override fun state(app: String): Long {
        val e = emulators[app]
        if (background) return if (e != null && isAtRest(e)) Mobile.EmulatorStopped else Mobile.EmulatorOpen
        // An emulator that Android does not show may run all the same.
        if (!top || e == null || e.packages.isEmpty()) return Mobile.EmulatorOpen
        return e.packages.minOf { prove(e, it) }
    }

    /** Android stopped every package of it, and none was opened since. */
    fun isAtRest(e: Emulator) = e.packages.isNotEmpty() && e.packages.all(::isStopped)

    /** The package the player has to close, null when every one is closed. */
    @Synchronized
    fun open(e: Emulator): String? = e.packages.firstOrNull { prove(e, it) == Mobile.EmulatorOpen }

    private fun prove(e: Emulator, name: String): Long {
        proven[name]?.let { return it }
        val state = if (isStopped(name)) Mobile.EmulatorStopped else ofScreens(e, name)
        if (state != Mobile.EmulatorOpen) proven[name] = state
        return state
    }

    private fun isStopped(name: String) = isStopped(context, name)

    companion object {
        /** Android says that nothing of this application runs. */
        fun isStopped(context: Context, name: String) = runCatching {
            context.packageManager.getApplicationInfo(name, 0).flags and ApplicationInfo.FLAG_STOPPED != 0
        }.getOrDefault(false)
    }

    /** The player gave the usage access; it is offered, never required. */
    fun allowed(): Boolean = context.getSystemService(AppOpsManager::class.java)
        .unsafeCheckOpNoThrow(AppOpsManager.OPSTR_GET_USAGE_STATS, Process.myUid(), context.packageName) == AppOpsManager.MODE_ALLOWED

    private fun ofScreens(e: Emulator, name: String): Long = runCatching {
        if (!allowed()) return@runCatching Mobile.EmulatorOpen
        // The whole journal, in its order: no date is read (INV-16).
        val events = context.getSystemService(UsageStatsManager::class.java).queryEvents(0, Long.MAX_VALUE)
        val screens = Screens(name, e.leftScreens, e.gameScreens)
        val event = UsageEvents.Event()
        while (events.hasNextEvent()) {
            events.getNextEvent(event)
            when (event.eventType) {
                UsageEvents.Event.DEVICE_STARTUP -> screens.started()
                UsageEvents.Event.ACTIVITY_RESUMED -> screens.shown(event.packageName.orEmpty(), event.className.orEmpty())
            }
        }
        screens.state
    }.getOrDefault(Mobile.EmulatorOpen)
}

/** Follows the screens of one emulator, in their order. A game is left when a
 *  screen of left comes right after one of game: coming back to the emulator
 *  from elsewhere proves nothing, for another application may have opened the
 *  game apart. A screen of neither list counts as a game. */
class Screens(private val name: String, private val left: List<String>, private val game: List<String>) {
    var state = Mobile.EmulatorOpen
        private set
    private var before = ""

    /** The screen before is one the emulator opened from a screen of left,
     *  with no game: its settings, for example. */
    private var aside = false

    /** The console started: no process of before runs. */
    fun started() {
        state = Mobile.EmulatorStopped
        before = ""
        aside = false
    }

    fun shown(app: String, screen: String) {
        val follows = before.isNotEmpty()
        val closed = state != Mobile.EmulatorOpen
        when {
            app != name -> {
                before = ""
                aside = false
                return
            }
            screen in left -> {
                state = if (closed || follows && (before in game || aside)) Mobile.EmulatorLeft else Mobile.EmulatorOpen
                aside = false
            }
            else -> {
                aside = screen !in game && follows && (closed && before in left || aside)
                state = Mobile.EmulatorOpen
            }
        }
        before = screen
    }
}
