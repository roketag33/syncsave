package daemon

// PackagingAndroid is Config.Packaging for the operations that run inside
// the Android application (story 10.7): its file is the APK, which Android
// installs over the application, state folder and all.
const PackagingAndroid = "android"

// UpdateProgress returns the download in progress of an update, nil when
// there is none. It never waits for another operation.
func (o *Ops) UpdateProgress() *UpdateProgress { return o.updateProgress() }
