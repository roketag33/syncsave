package app.syncsave.android

import android.Manifest
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Environment
import android.os.ParcelFileDescriptor
import android.provider.Settings
import android.system.Os

/** A game to open: the path of its file, as the kernel names it here, the core
 *  of RetroArch that made its save, and the file itself, open. Never logged,
 *  never kept. */
class Ready(val path: String, val core: String, val file: ParcelFileDescriptor? = null) {
    companion object {
        fun of(fd: ParcelFileDescriptor, core: String) = Ready(Os.readlink("/proc/self/fd/${fd.fd}"), core, fd)

        /** The name of a file for an application that reads the shared storage:
         *  a documents provider may give the one under which Android mounts
         *  /storage for the user. */
        fun shared(path: String) = Regex("^/mnt/user/\\d+/").replace(path, "/storage/")
    }
}

/** Opens one game in its emulator instead of its list: one recipe by emulator,
 *  each read in its source (EXPERIENCE.md, section Android). The rule for a
 *  recipe: the emulator reads and writes the same save as when the player
 *  opens the game from its list. What depends on the game is in the Core
 *  (mobile/opening.go); these recipes are not in the catalogue, whose format
 *  the published versions read strictly. */
class Opener(private val context: Context) {
    private val packages get() = context.packageManager

    /** Whether the build installed opens a game that SyncSave names, as things
     *  are now. */
    fun can(e: Emulator): Boolean = e.installed?.let { name ->
        runCatching {
            when (e.id) {
                "melonds" -> packages.getPackageInfo(name, 0).longVersionCode in MELON_READ && exported(name, MELON_GAME)
                // Told to open a game while another one is on, RetroArch 1.22
                // ends at once without writing the save of that one, and the
                // versions before stay on it: only once it is stopped. The
                // build of Google Play does not read a path of the storage.
                "retroarch" -> Closure.isStopped(context, name) && readsStorage(name) && exported(name, RETRO_GAME)
                else -> false
            }
        }.getOrDefault(false)
    } == true

    /** Without the core of the game, it stays on a black screen. */
    fun saysNothing(e: Emulator) = e.id == "retroarch"

    /** What opens the game; list is what opens the emulator, and under puts it
     *  under the game. Null when this game cannot be named to it for sure. */
    fun intents(e: Emulator, list: Intent, game: Ready, under: Boolean): Array<Intent>? {
        val name = e.installed ?: return null
        if (!can(e)) return null
        return when (e.id) {
            "melonds" -> game.file?.let { file -> listOfNotNull(list.takeIf { under }, melon(name, game, file)).toTypedArray() }
            "retroarch" -> if (Ready.shared(game.path).startsWith("/storage/") && game.core.isNotEmpty()) arrayOf(retro(name, game)) else null
            else -> null
        }
    }

    /** An address of ours, which names the game and is never read (GameName):
     *  melonDS opens the one of its own list, or says that it finds none. Never
     *  the address of the file itself: melonDS would open a game it does not
     *  know, and put its save in its private folder, away from the one of the
     *  player. Nor the extra PATH: melonDS 2.0.1 then reads its list while it
     *  fills it, and dies when other games were played. With its list under the game, leaving the game shows it, which tells that the
     *  game was left (Closure). */
    private fun melon(name: String, game: Ready, file: ParcelFileDescriptor) = Intent("$name.LAUNCH_ROM")
        .setComponent(ComponentName(name, MELON_GAME))
        .setData(GameName.offer(context, game, file))
        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_GRANT_READ_URI_PERMISSION)

    /** What its own first screen gives to the one of the games
     *  (MainMenuActivity.startRetroActivity), with the core and the game: the
     *  same settings, so the same folder of saves. */
    private fun retro(name: String, game: Ready): Intent {
        val app = packages.getApplicationInfo(name, 0)
        val storage = Environment.getExternalStorageDirectory().absolutePath
        val own = "$storage/Android/data/$name/files"
        return Intent().setComponent(ComponentName(name, RETRO_GAME))
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            .putExtra("ROM", Ready.shared(game.path))
            .putExtra("LIBRETRO", "${app.dataDir}/cores/${game.core}_libretro_android.so")
            .putExtra("CONFIGFILE", "$own/retroarch.cfg")
            .putExtra("IME", Settings.Secure.getString(context.contentResolver, Settings.Secure.DEFAULT_INPUT_METHOD))
            .putExtra("DATADIR", app.dataDir)
            .putExtra("APK", app.sourceDir)
            .putExtra("SDCARD", storage)
            .putExtra("EXTERNAL", own)
    }

    private fun exported(name: String, screen: String) = packages.getActivityInfo(ComponentName(name, screen), 0).exported

    /** The builds of the site: up to 1.22 they keep the storage of before
     *  Android 11, the next ones ask for every file. */
    private fun readsStorage(name: String): Boolean {
        val info = packages.getPackageInfo(name, PackageManager.GET_PERMISSIONS)
        val asked = info.requestedPermissions.orEmpty()
        return Manifest.permission.MANAGE_EXTERNAL_STORAGE in asked ||
            Manifest.permission.WRITE_EXTERNAL_STORAGE in asked && (info.applicationInfo?.targetSdkVersion ?: Int.MAX_VALUE) < 30
    }

    private companion object {
        const val MELON_GAME = "me.magnum.melonds.ui.emulator.EmulatorActivity"
        const val RETRO_GAME = "com.retroarch.browser.retroactivity.RetroActivityFuture"

        /** The versions whose source was read, 2.0.0 to the nightly one of
         *  2027-01-01: they compare the file behind an address with those of
         *  their list before they read it (FileSystemRomsRepository). Another
         *  order would put a save in the private folder: a new version opens on
         *  its list until it is read too. */
        val MELON_READ = 39L..41L
    }
}
