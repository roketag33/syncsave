package app.syncsave.fakes

/** The ids of Eden: "root" for its root, "root/" for the folder of it. */
class EdenProvider : WholeFolders() {
    override val rootFolder get() = "$root/"
    override val title get() = "Eden"
}

/** The ids of RetroArch from Google Play: absolute paths. */
class RetroProvider : OneFilePerGame() {
    override val root get() = "/storage/emulated/0/Android/data/${requireNotNull(context).packageName}/files/RetroArch"
    override val title get() = "RetroArch"
}
