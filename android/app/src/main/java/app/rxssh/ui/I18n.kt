package app.rxssh.ui

import android.content.Context
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue

/**
 * App texts in Persian (default) and English. Switching is instant: the UI
 * reads [I18n.lang] (Compose state) and flips layout direction with it.
 */
object I18n {
    var lang by mutableStateOf("fa")
        private set

    val rtl: Boolean get() = lang == "fa"

    fun load(ctx: Context) {
        lang = ctx.getSharedPreferences("ui", Context.MODE_PRIVATE).getString("lang", "fa") ?: "fa"
    }

    fun set(ctx: Context, l: String) {
        lang = l
        ctx.getSharedPreferences("ui", Context.MODE_PRIVATE).edit().putString("lang", l).apply()
    }

    /** Translated text; {name} placeholders are replaced from [args]. */
    fun t(key: String, vararg args: Pair<String, Any?>): String {
        val pair = S[key] ?: return key
        var s = if (lang == "fa") pair.first else pair.second
        for ((k, v) in args) s = s.replace("{$k}", num(v?.toString() ?: ""))
        return s
    }

    /** Persian digits in Persian mode. */
    fun num(s: String): String {
        if (lang != "fa") return s
        val b = StringBuilder(s.length)
        for (c in s) b.append(if (c in '0'..'9') '۰' + (c - '0') else c)
        return b.toString()
    }

    /** User-facing message for a core error code. */
    fun error(code: String, params: Map<String, String> = emptyMap()): String {
        val key = "err.$code"
        if (!S.containsKey(key)) return t("err.internal")
        return t(key, *params.map { it.key to it.value }.toTypedArray())
    }

    private val S: Map<String, Pair<String, String>> = mapOf(
        // common
        "ok" to ("تأیید" to "OK"),
        "cancel" to ("لغو" to "Cancel"),
        "close" to ("بستن" to "Close"),
        "save" to ("ذخیره" to "Save"),
        "delete" to ("حذف" to "Delete"),
        "edit" to ("ویرایش" to "Edit"),
        "retry" to ("تلاش دوباره" to "Retry"),
        "back" to ("بازگشت" to "Back"),
        "yes" to ("بله" to "Yes"),
        "no" to ("خیر" to "No"),
        "loading" to ("در حال بارگذاری…" to "Loading…"),
        "copied" to ("کپی شد" to "Copied"),
        "technical" to ("جزئیات فنی" to "Technical details"),

        // onboarding
        "ob.skip" to ("رد کردن" to "Skip"),
        "ob.next" to ("بعدی" to "Next"),
        "ob.start" to ("شروع" to "Get started"),
        "ob.1.title" to ("به RX SSH خوش آمدید" to "Welcome to RX SSH"),
        "ob.1.body" to ("کلاینت SSH و SFTP برای مدیریت سرورها از روی گوشی؛ ترمینال، فایل‌ها و آرشیوها در یک برنامه." to "An SSH and SFTP client for managing your servers from your phone: terminal, files and archives in one app."),
        "ob.2.title" to ("ساخته‌شده برای اینترنت ضعیف" to "Built for weak internet"),
        "ob.2.body" to ("ترمینال و انتقال فایل اتصال جداگانه دارند و کندی یکی، دیگری را قطع نمی‌کند. بعد از قطعی، خودکار دوباره وصل می‌شود و انتقال‌ها از همان نقطه ادامه پیدا می‌کنند." to "Terminal and transfers use separate connections, so one never stalls the other. After a drop it reconnects by itself and transfers resume where they stopped."),
        "ob.3.title" to ("فایل‌ها و آرشیوها" to "Files and archives"),
        "ob.3.body" to ("ZIP، TAR، 7Z و RAR را روی خود سرور استخراج کنید: همهٔ فایل‌ها پیش از شروع بررسی امنیتی می‌شوند، درصد پیشرفت را می‌بینید و با لغو، چیزی نیمه‌کاره باقی نمی‌ماند." to "Extract ZIP, TAR, 7Z and RAR on the server itself: every file is checked before starting, you see the progress, and cancelling leaves nothing half-done."),
        "ob.4.title" to ("امن و بی‌دردسر" to "Secure by design"),
        "ob.4.body" to ("رمزها با Android Keystore رمزنگاری می‌شوند، کلید سرور پیش از اتصال تأیید می‌شود و هیچ چیزی بدون اجازهٔ شما روی سرور نصب نمی‌شود." to "Passwords are encrypted with the Android Keystore, server keys are verified before connecting, and nothing is installed on your servers without your permission."),

        // servers
        "servers.title" to ("سرورها" to "Servers"),
        "servers.add" to ("افزودن سرور" to "Add server"),
        "servers.empty" to ("هنوز سروری اضافه نکرده‌اید" to "No servers yet"),
        "servers.emptyHint" to ("برای شروع، اطلاعات اولین سرور را وارد کنید." to "Add your first server to get started."),
        "servers.duplicate" to ("ایجاد نسخهٔ مشابه" to "Duplicate"),
        "servers.deleteTitle" to ("حذف سرور" to "Delete server"),
        "servers.deleteBody" to ("«{name}» و اطلاعات ورود ذخیره‌شده‌اش حذف شود؟" to "Delete “{name}” and its saved credentials?"),
        "servers.copySuffix" to ("کپی" to "copy"),

        // server form
        "form.newTitle" to ("سرور جدید" to "New server"),
        "form.editTitle" to ("ویرایش سرور" to "Edit server"),
        "form.name" to ("نام" to "Name"),
        "form.host" to ("آدرس (IP یا دامنه)" to "Host (IP or domain)"),
        "form.port" to ("پورت" to "Port"),
        "form.user" to ("نام کاربری" to "Username"),
        "form.auth" to ("روش ورود" to "Sign-in method"),
        "form.authPassword" to ("رمز عبور" to "Password"),
        "form.authKey" to ("کلید خصوصی" to "Private key"),
        "form.password" to ("رمز عبور" to "Password"),
        "form.passwordSaved" to ("ذخیره شده؛ برای تغییر، رمز جدید را بنویسید" to "Saved; type a new one to change it"),
        "form.passwordHint" to ("اگر خالی بماند، هنگام اتصال پرسیده می‌شود" to "Leave empty to be asked when connecting"),
        "form.key" to ("متن کلید خصوصی (OpenSSH یا PEM)" to "Private key text (OpenSSH or PEM)"),
        "form.keySaved" to ("کلید ذخیره شده است" to "A key is saved"),
        "form.keyFromFile" to ("خواندن از فایل" to "Load from file"),
        "form.passphrase" to ("عبارت عبور کلید (اختیاری)" to "Key passphrase (optional)"),
        "form.advanced" to ("تنظیمات بیشتر" to "More options"),
        "form.startupDir" to ("پوشهٔ شروع فایل‌ها" to "Start folder for files"),
        "form.tmux" to ("حفظ نشست ترمینال با tmux" to "Keep the terminal session with tmux"),
        "form.tmuxHelp" to ("بعد از قطعی کامل، به همان نشست قبلی وصل می‌شود (tmux باید روی سرور نصب باشد)." to "After a full disconnect you return to the same session (tmux must be installed on the server)."),
        "form.required" to ("آدرس و نام کاربری لازم است" to "Host and username are required"),

        // session
        "tab.terminal" to ("ترمینال" to "Terminal"),
        "tab.files" to ("فایل‌ها" to "Files"),
        "tab.transfers" to ("انتقال‌ها" to "Transfers"),
        "session.disconnect" to ("قطع اتصال" to "Disconnect"),
        "led.connected" to ("متصل" to "Connected"),
        "led.connecting" to ("در حال اتصال" to "Connecting"),
        "led.lost" to ("قطع شده" to "Disconnected"),
        "led.idle" to ("آماده" to "Ready"),

        // terminal
        "term.connecting" to ("در حال اتصال…" to "Connecting…"),
        "term.reconnecting" to ("اتصال قطع شد؛ تلاش {n}…" to "Connection lost; attempt {n}…"),
        "term.disconnected" to ("اتصال قطع است" to "Disconnected"),
        "term.failed" to ("اتصال ناموفق بود" to "Connection failed"),
        "term.exited" to ("نشست تمام شد" to "Session ended"),
        "term.reconnect" to ("اتصال دوباره" to "Reconnect"),
        "term.paste" to ("چسباندن" to "Paste"),
        "term.pasteTitle" to ("چسباندن چندخطی" to "Multi-line paste"),
        "term.pasteBody" to ("این متن {n} خط دارد و ممکن است چند دستور را اجرا کند. ادامه می‌دهید؟" to "This text has {n} lines and may run several commands. Continue?"),
        "term.noWebView" to ("نمایش ترمینال به Android System WebView به‌روز نیاز دارد." to "The terminal needs an up-to-date Android System WebView."),

        // files
        "files.up" to ("پوشهٔ بالاتر" to "Up"),
        "files.home" to ("خانه" to "Home"),
        "files.refresh" to ("بارگذاری دوباره" to "Refresh"),
        "files.hidden" to ("فایل‌های مخفی" to "Hidden files"),
        "files.newFolder" to ("پوشهٔ جدید" to "New folder"),
        "files.upload" to ("آپلود" to "Upload"),
        "files.download" to ("دانلود" to "Download"),
        "files.rename" to ("تغییر نام" to "Rename"),
        "files.extract" to ("استخراج" to "Extract"),
        "files.compress" to ("فشرده‌سازی" to "Compress"),
        "files.copyPath" to ("کپی مسیر" to "Copy path"),
        "files.empty" to ("این پوشه خالی است" to "This folder is empty"),
        "files.name" to ("نام" to "Name"),
        "files.selected" to ("{n} مورد انتخاب شده" to "{n} selected"),
        "files.deleteTitle" to ("حذف" to "Delete"),
        "files.deleteBody" to ("{n} مورد برای همیشه از سرور حذف شود؟" to "Permanently delete {n} item(s) from the server?"),
        "files.queuedUpload" to ("{n} فایل به صف آپلود اضافه شد" to "{n} file(s) queued for upload"),
        "files.queuedDownload" to ("{n} فایل به صف دانلود اضافه شد؛ بعد از اتمام در Download/RX SSH ذخیره می‌شود" to "{n} file(s) queued; they will be saved to Download/RX SSH"),
        "files.preparing" to ("در حال آماده‌سازی فایل‌ها…" to "Preparing files…"),
        "files.saved" to ("ذخیره شد در {path}" to "Saved to {path}"),
        "files.savedKept" to ("دانلود شد ولی به Downloads منتقل نشد؛ در حافظهٔ برنامه ماند" to "Downloaded, but could not be moved to Downloads; kept in app storage"),

        // archive
        "ar.extractTitle" to ("استخراج آرشیو" to "Extract archive"),
        "ar.modeFolder" to ("در پوشهٔ جدید هم‌نام" to "Into a new folder with the same name"),
        "ar.modeHere" to ("در همین پوشه" to "Into this folder"),
        "ar.overwrite" to ("بازنویسی فایل‌های موجود" to "Overwrite existing files"),
        "ar.contents" to ("محتوای آرشیو" to "Archive contents"),
        "ar.entries" to ("{n} مورد" to "{n} item(s)"),
        "ar.entriesSize" to ("{n} مورد، {size} پس از استخراج" to "{n} item(s), {size} when extracted"),
        "ar.entriesFirst" to ("{n} مورد اول نمایش داده شده" to "Showing the first {n} items"),
        "ar.singleFile" to ("فایل فشردهٔ تکی" to "Single compressed file"),
        "ar.note" to ("پیش از شروع، همهٔ فایل‌ها بررسی امنیتی و فضای خالی سنجیده می‌شود. استخراج روی خود سرور انجام می‌شود و با قطع اینترنت متوقف نمی‌شود. با لغو، چیزی در مقصد باقی نمی‌ماند." to "Before starting, every file is checked and free space is measured. Extraction runs on the server and keeps going if your connection drops. Cancelling leaves nothing behind."),
        "ar.toolMissing" to ("ابزار استخراج {format} روی سرور نصب نیست. RX SSH بدون اجازهٔ شما چیزی نصب نمی‌کند." to "No tool for {format} is installed on the server. RX SSH never installs anything without your permission."),
        "ar.compressTitle" to ("فشرده‌سازی روی سرور" to "Compress on server"),
        "ar.format" to ("قالب" to "Format"),
        "ar.level" to ("سطح فشرده‌سازی: {n}" to "Compression level: {n}"),
        "ar.output" to ("فایل خروجی" to "Output file"),
        "ar.checking" to ("در حال بررسی محتوای آرشیو…" to "Checking archive contents…"),
        "ar.checkingN" to ("در حال بررسی… ({n} فایل)" to "Checking… ({n} files)"),
        "ar.running" to ("در حال اجرا…" to "Running…"),
        "ar.runningPct" to ("در حال اجرا… {n}٪" to "Running… {n}%"),
        "ar.finishing" to ("در حال انتقال فایل‌ها به مقصد…" to "Moving files into place…"),
        "ar.reconnecting" to ("اتصال قطع شده؛ عملیات روی سرور ادامه دارد…" to "Connection lost; the job keeps running on the server…"),
        "ar.retrying" to ("تلاش دوباره با ابزار دیگر…" to "Retrying with another tool…"),
        "ar.done" to ("با موفقیت انجام شد" to "Completed"),
        "ar.failed" to ("ناموفق بود" to "Failed"),
        "ar.cancelled" to ("لغو شد" to "Cancelled"),
        "ar.cleaned" to ("همهٔ فایل‌هایی که این عملیات ساخته بود پاک شدند؛ چیزی باقی نماند." to "Everything this job created was removed; nothing was left behind."),
        "ar.currentFile" to ("فایل فعلی" to "Current file"),
        "ar.hide" to ("پنهان کردن" to "Hide"),
        "ar.stopping" to ("در حال توقف…" to "Stopping…"),
        "ar.background" to ("می‌توانید این پنجره را ببندید؛ عملیات روی سرور ادامه پیدا می‌کند." to "You can close this; the job continues on the server."),
        "ar.jobs" to ("عملیات آرشیو" to "Archive jobs"),

        // transfers
        "tr.empty" to ("انتقالی در صف نیست" to "No transfers"),
        "tr.pause" to ("توقف موقت" to "Pause"),
        "tr.resume" to ("ادامه" to "Resume"),
        "tr.cancel" to ("لغو" to "Cancel"),
        "tr.remove" to ("حذف از فهرست" to "Remove from list"),
        "tr.clear" to ("پاک کردن تمام‌شده‌ها" to "Clear finished"),
        "tr.status.queued" to ("در صف" to "Queued"),
        "tr.status.running" to ("در حال انتقال" to "Transferring"),
        "tr.status.paused" to ("متوقف" to "Paused"),
        "tr.status.waiting" to ("در انتظار اتصال" to "Waiting for connection"),
        "tr.status.completed" to ("کامل شد" to "Completed"),
        "tr.status.failed" to ("ناموفق" to "Failed"),
        "tr.status.cancelled" to ("لغو شد" to "Cancelled"),
        "tr.status.skipped" to ("رد شد" to "Skipped"),
        "tr.savedTo" to ("در Download/RX SSH" to "In Download/RX SSH"),

        // settings
        "set.title" to ("تنظیمات" to "Settings"),
        "set.language" to ("زبان" to "Language"),
        "set.theme" to ("ظاهر" to "Appearance"),
        "set.themeDark" to ("تیره" to "Dark"),
        "set.themeLight" to ("روشن" to "Light"),
        "set.themeSystem" to ("مطابق سیستم" to "System"),
        "set.weak" to ("حالت اینترنت ضعیف" to "Weak internet mode"),
        "set.weakHelp" to ("یک انتقال هم‌زمان، بسته‌های کوچک‌تر و صبر بیشتر پیش از قطع اتصال." to "One transfer at a time, smaller chunks and more patience before dropping a connection."),
        "set.intro" to ("نمایش دوبارهٔ معرفی" to "Show the introduction again"),
        "set.about" to ("درباره" to "About"),
        "set.version" to ("نسخه {v}" to "Version {v}"),

        // prompts
        "pr.hostTitle" to ("تأیید کلید سرور" to "Verify server key"),
        "pr.hostBody" to ("اولین بار است که به {host} وصل می‌شوید. اثر انگشت کلید را با سرور مقایسه کنید:" to "This is the first connection to {host}. Compare the key fingerprint with the server:"),
        "pr.hostChanged" to ("هشدار: کلید این سرور با کلید ذخیره‌شده فرق دارد! ممکن است کسی در مسیر ارتباط باشد." to "Warning: this server's key differs from the saved one! Someone may be intercepting the connection."),
        "pr.trust" to ("اعتماد و ذخیره" to "Trust and save"),
        "pr.once" to ("فقط این بار" to "Only this time"),
        "pr.secretTitle" to ("اطلاعات ورود" to "Sign in"),
        "pr.password" to ("رمز عبور {user}@{host}" to "Password for {user}@{host}"),
        "pr.passphrase" to ("عبارت عبور کلید" to "Key passphrase"),
        "pr.remember" to ("ذخیرهٔ امن" to "Save securely"),

        // notifications
        "notif.channelActive" to ("اتصال‌های فعال" to "Active connections"),
        "notif.channelDone" to ("دانلودهای تمام‌شده" to "Finished downloads"),
        "notif.active" to ("اتصال و انتقال‌ها در پس‌زمینه فعال است" to "Connections and transfers are active"),
        "notif.downloaded" to ("دانلود شد (Download/RX SSH)" to "Downloaded (Download/RX SSH)"),
        "notif.downloadKept" to ("دانلود شد" to "Downloaded"),

        // startup
        "start.failed" to ("راه‌اندازی هستهٔ برنامه ناموفق بود" to "The app core failed to start"),

        // errors (codes from the core)
        "err.internal" to ("خطای داخلی رخ داد." to "An internal error occurred."),
        "err.invalid_input" to ("ورودی نامعتبر است." to "Invalid input."),
        "err.network" to ("خطای شبکه." to "Network error."),
        "err.timeout" to ("زمان انتظار تمام شد." to "The operation timed out."),
        "err.connection_reset" to ("اتصال قطع شد." to "The connection was reset."),
        "err.connection_refused" to ("سرور اتصال را نپذیرفت. پورت یا سرویس SSH را بررسی کنید." to "The server refused the connection. Check the port and the SSH service."),
        "err.host_unreachable" to ("سرور در دسترس نیست. اینترنت را بررسی کنید." to "The server is unreachable. Check your internet."),
        "err.dns" to ("نام سرور پیدا نشد." to "The server name was not found."),
        "err.stalled" to ("انتقال پیشرفت نداشت؛ در انتظار اتصال…" to "The transfer stalled; waiting for the connection…"),
        "err.auth_failed" to ("ورود ناموفق بود. نام کاربری، رمز یا کلید را بررسی کنید." to "Sign-in failed. Check the username, password or key."),
        "err.host_key_mismatch" to ("اتصال به دلیل تغییر کلید امنیتی سرور متوقف شد." to "Stopped: the server's security key has changed."),
        "err.host_key_rejected" to ("کلید سرور پذیرفته نشد." to "The server key was rejected."),
        "err.permission_denied" to ("دسترسی لازم وجود ندارد." to "Permission denied."),
        "err.not_found" to ("فایل یا مسیر پیدا نشد." to "File or path not found."),
        "err.already_exists" to ("فایلی با این نام وجود دارد." to "A file with this name already exists."),
        "err.disk_full" to ("فضای دیسک کافی نیست." to "Not enough disk space."),
        "err.insufficient_space" to ("فضای خالی کافی نیست: حدود {need} لازم است ولی فقط {free} آزاد است." to "Not enough free space: about {need} is needed but only {free} is free."),
        "err.source_changed" to ("فایل مبدأ وسط انتقال تغییر کرد." to "The source file changed during the transfer."),
        "err.resume_unverified" to ("صحت بخش منتقل‌شده تأیید نشد؛ از ابتدا شروع کنید." to "The partial data could not be verified; start over."),
        "err.verify_failed" to ("بررسی صحت فایل ناموفق بود." to "File verification failed."),
        "err.cancelled" to ("لغو شد." to "Cancelled."),
        "err.tool_missing" to ("ابزار لازم برای {format} روی سرور نصب نیست." to "No tool for {format} is installed on the server."),
        "err.unsupported" to ("روی این سرور پشتیبانی نمی‌شود." to "Not supported on this server."),
        "err.unsafe_archive" to ("آرشیو شامل مسیرهای ناامن است و استخراج نشد." to "The archive contains unsafe paths and was not extracted."),
        "err.not_connected" to ("اتصال برقرار نیست." to "Not connected."),
        "err.command_failed" to ("اجرای دستور روی سرور ناموفق بود." to "The command failed on the server."),
        "err.vault_unavailable" to ("ذخیره‌سازی امن در دسترس نیست." to "Secure storage is unavailable."),
        "err.secret_missing" to ("اطلاعات ورود لازم است." to "Credentials are required."),
        "err.connection_lost" to ("اتصال موقتاً قطع شده است." to "The connection is temporarily lost."),
        "err.limit_reached" to ("تعداد موارد بیش از حد مجاز است." to "Too many items."),

        // terminal tabs
        "term.tab" to ("ترمینال {n}" to "Terminal {n}"),
        "term.new" to ("ترمینال جدید" to "New terminal"),
        "term.close" to ("بستن" to "Close"),
        "term.closeTitle" to ("بستن ترمینال" to "Close terminal"),
        "term.closeBody" to ("«{name}» بسته شود؟ برنامه‌ای که در آن اجرا می‌شود متوقف می‌شود (مگر با tmux)." to "Close “{name}”? Programs running in it stop (unless you use tmux)."),
        "term.none" to ("ترمینالی باز نیست" to "No terminal open"),
        "term.noneHint" to ("می‌توانید برای این سرور چند ترمینال هم‌زمان باز کنید." to "You can open several terminals for this server at once."),

        // session tabs
        "tab.monitor" to ("مانیتور" to "Monitor"),
        "tab.more" to ("بیشتر" to "More"),
        "tab.services" to ("سرویس‌ها" to "Services"),
        "tab.services.hint" to ("مدیریت سرویس‌های systemd و لاگ‌ها" to "Manage systemd services and logs"),
        "tab.commands" to ("دستورات ذخیره‌شده" to "Saved commands"),
        "tab.commands.hint" to ("اجرای سریع دستورات پرکاربرد در ترمینال" to "Run frequent commands in the terminal"),
        "tab.tunnels" to ("تونل‌ها" to "Tunnels"),
        "tab.tunnels.hint" to ("Port forwarding محلی، معکوس و SOCKS" to "Local, remote and SOCKS port forwarding"),
        "session.switch" to ("رفتن به سرور دیگر" to "Switch server"),
        "session.terms" to ("{n} ترمینال" to "{n} terminal(s)"),
        "session.disconnectBody" to ("اتصال این سرور قطع و {n} ترمینال باز آن بسته می‌شود." to "This server will be disconnected and its {n} open terminal(s) closed."),

        // servers (extra)
        "servers.search" to ("جستجوی سرور" to "Search servers"),
        "servers.favorites" to ("علاقه‌مندی‌ها" to "Favorites"),
        "servers.favorite" to ("افزودن به علاقه‌مندی‌ها" to "Add to favorites"),
        "servers.unfavorite" to ("حذف از علاقه‌مندی‌ها" to "Remove from favorites"),
        "servers.noMatch" to ("سروری پیدا نشد" to "No matching servers"),
        "servers.open" to ("نشست‌های باز" to "Open sessions"),
        "quick.title" to ("اتصال سریع" to "Quick connect"),
        "quick.hint" to ("به شکل user@host:port بنویسید. سرور ذخیره می‌شود و رمز هنگام اتصال پرسیده می‌شود." to "Type user@host:port. The server is saved and the password is asked when connecting."),
        "quick.connect" to ("اتصال" to "Connect"),

        // files (extra)
        "files.open" to ("باز کردن" to "Open"),
        "files.edit" to ("ویرایش" to "Edit"),
        "files.preview" to ("پیش‌نمایش" to "Preview"),
        "files.previewHtml" to ("پیش‌نمایش در مرورگر" to "Preview in browser"),
        "files.copy" to ("کپی" to "Copy"),
        "files.cut" to ("انتقال (برش)" to "Move (cut)"),
        "files.pasteHere" to ("چسباندن اینجا" to "Paste here"),
        "files.clipCopy" to ("{n} مورد برای کپی آماده است" to "{n} item(s) ready to copy"),
        "files.clipCut" to ("{n} مورد برای انتقال آماده است" to "{n} item(s) ready to move"),
        "files.copiedN" to ("{n} مورد کپی شد" to "{n} item(s) copied"),
        "files.moved" to ("{n} مورد منتقل شد" to "{n} item(s) moved"),
        "files.someFailed" to ("{n} مورد انجام نشد:" to "{n} item(s) failed:"),
        "files.newFile" to ("فایل جدید" to "New file"),
        "files.permissions" to ("دسترسی‌ها" to "Permissions"),
        "files.properties" to ("مشخصات" to "Properties"),
        "files.search" to ("جستجو" to "Search"),
        "files.selectAll" to ("انتخاب همه" to "Select all"),
        "files.showHidden" to ("نمایش فایل‌های مخفی" to "Show hidden files"),
        "files.hideHidden" to ("پنهان کردن فایل‌های مخفی" to "Hide hidden files"),
        "files.bookmarks" to ("نشان‌ها و مسیرهای اخیر" to "Bookmarks and recent"),
        "files.bookmarkHere" to ("نشان کردن این پوشه" to "Bookmark this folder"),
        "files.bookmarked" to ("نشان شد" to "Bookmarked"),
        "files.noBookmarks" to ("هنوز نشانی ندارید" to "No bookmarks yet"),
        "files.recent" to ("مسیرهای اخیر" to "Recent folders"),
        "files.go" to ("برو" to "Go"),
        "files.truncated" to ("این پوشه موارد زیادی دارد؛ فقط بخشی نمایش داده شده است." to "This folder is very large; only part of it is shown."),
        "perm.owner" to ("مالک" to "Owner"),
        "perm.group" to ("گروه" to "Group"),
        "perm.others" to ("دیگران" to "Others"),
        "perm.octal" to ("عددی (مثلاً 755)" to "Octal (e.g. 755)"),
        "perm.recursive" to ("اعمال روی همهٔ محتوای پوشه" to "Apply to everything inside"),
        "prop.path" to ("مسیر" to "Path"),
        "prop.realPath" to ("مسیر واقعی" to "Real path"),
        "prop.link" to ("مقصد پیوند" to "Link target"),
        "prop.type" to ("نوع" to "Type"),
        "prop.size" to ("حجم" to "Size"),
        "prop.calc" to ("محاسبه" to "Calculate"),
        "prop.modified" to ("آخرین تغییر" to "Modified"),
        "prop.owner" to ("مالک:گروه" to "Owner:group"),
        "search.pattern" to ("نام یا الگو (مثلاً *.log)" to "Name or pattern (e.g. *.log)"),
        "search.recursive" to ("جستجو در زیرپوشه‌ها" to "Search subfolders"),
        "search.none" to ("چیزی پیدا نشد" to "Nothing found"),
        "search.count" to ("{n} نتیجه" to "{n} result(s)"),

        // editor
        "ed.saved" to ("ذخیره شد" to "Saved"),
        "ed.readOnly" to ("فقط‌خواندنی" to "Read-only"),
        "ed.preview" to ("پیش‌نمایش" to "Preview"),
        "ed.code" to ("کد" to "Code"),
        "ed.find" to ("جستجو در متن" to "Find"),
        "ed.wrap" to ("شکستن خطوط بلند" to "Word wrap"),
        "ed.bigger" to ("متن بزرگ‌تر" to "Larger text"),
        "ed.smaller" to ("متن کوچک‌تر" to "Smaller text"),
        "ed.reload" to ("بارگذاری دوباره از سرور" to "Reload from server"),
        "ed.tooLarge" to ("این فایل بزرگ است ({size}) و باز کردنش روی اینترنت ضعیف زمان می‌برد." to "This file is large ({size}) and may take a while on a weak connection."),
        "ed.openAnyway" to ("باز کن" to "Open anyway"),
        "ed.binary" to ("این فایل متنی نیست و در ویرایشگر باز نمی‌شود. می‌توانید آن را دانلود کنید." to "This is not a text file and can't be edited. You can download it instead."),
        "ed.conflictTitle" to ("فایل روی سرور تغییر کرده" to "The file changed on the server"),
        "ed.conflictBody" to ("از وقتی فایل را باز کرده‌اید، کس دیگری یا برنامهٔ دیگری آن را تغییر داده است." to "Someone or something changed this file since you opened it."),
        "ed.overwrite" to ("بازنویسی با نسخهٔ من" to "Overwrite with mine"),
        "ed.loadTheirs" to ("بارگذاری نسخهٔ سرور" to "Load server version"),
        "ed.unsavedTitle" to ("تغییرات ذخیره نشده" to "Unsaved changes"),
        "ed.unsavedBody" to ("تغییرات این فایل ذخیره نشده است." to "This file has unsaved changes."),
        "ed.discard" to ("دور ریختن" to "Discard"),

        // monitor
        "mon.overview" to ("نمای کلی" to "Overview"),
        "mon.processes" to ("پردازه‌ها" to "Processes"),
        "mon.cpu" to ("پردازنده" to "CPU"),
        "mon.load" to ("بار سیستم" to "Load"),
        "mon.memory" to ("حافظه" to "Memory"),
        "mon.swap" to ("Swap" to "Swap"),
        "mon.network" to ("شبکه" to "Network"),
        "mon.disks" to ("دیسک‌ها" to "Disks"),
        "mon.uptime" to ("روشن از {t} پیش" to "Up for {t}"),
        "mon.dhm" to ("{d} روز و {h} ساعت" to "{d}d {h}h {m}m"),
        "mon.hm" to ("{h} ساعت و {m} دقیقه" to "{h}h {m}m"),
        "mon.paused" to ("در حالت اینترنت ضعیف، مانیتور برای صرفه‌جویی متوقف است." to "The monitor is paused in weak internet mode to save bandwidth."),
        "mon.filter" to ("فیلتر (نام، کاربر یا PID)" to "Filter (name, user or PID)"),
        "mon.killTitle" to ("پردازهٔ {pid}" to "Process {pid}"),
        "mon.killBody" to ("TERM پردازه را با احترام می‌بندد؛ KILL فوراً متوقفش می‌کند." to "TERM asks the process to exit; KILL stops it immediately."),
        "mon.term" to ("پایان (TERM)" to "End (TERM)"),
        "mon.kill" to ("توقف اجباری (KILL)" to "Force (KILL)"),

        // services
        "svc.unavailable" to ("systemd روی این سرور در دسترس نیست" to "systemd is not available on this server"),
        "svc.unavailableHint" to ("مدیریت سرویس‌ها به systemctl نیاز دارد." to "Service management needs systemctl."),
        "svc.filter" to ("جستجوی سرویس" to "Search services"),
        "svc.running" to ("فقط فعال‌ها" to "Running only"),
        "svc.start" to ("شروع" to "Start"),
        "svc.stop" to ("توقف" to "Stop"),
        "svc.restart" to ("راه‌اندازی دوباره" to "Restart"),
        "svc.reload" to ("بارگذاری تنظیمات" to "Reload"),
        "svc.enable" to ("فعال در بوت" to "Enable"),
        "svc.disable" to ("غیرفعال در بوت" to "Disable"),
        "svc.status" to ("وضعیت" to "Status"),
        "svc.logs" to ("لاگ‌ها" to "Logs"),
        "svc.follow" to ("دنبال کردن زنده" to "Follow live"),
        "svc.stopFollow" to ("توقف دنبال کردن" to "Stop following"),
        "svc.done" to ("انجام شد" to "Done"),
        "svc.sudoTitle" to ("رمز sudo" to "sudo password"),
        "svc.sudoBody" to ("این کار به دسترسی مدیر نیاز دارد. رمز فقط برای همین دستور استفاده و ذخیره نمی‌شود." to "This needs administrator rights. The password is used for this command only and is not saved."),

        // saved commands
        "cmd.filter" to ("جستجوی دستور" to "Search commands"),
        "cmd.empty" to ("دستور ذخیره‌شده‌ای ندارید" to "No saved commands"),
        "cmd.emptyHint" to ("دستورات پرکاربرد را ذخیره کنید تا با یک لمس در ترمینال اجرا شوند." to "Save frequent commands to run them in the terminal with one tap."),
        "cmd.add" to ("دستور جدید" to "New command"),
        "cmd.edit" to ("ویرایش دستور" to "Edit command"),
        "cmd.body" to ("دستور" to "Command"),
        "cmd.description" to ("توضیح (اختیاری)" to "Description (optional)"),
        "cmd.varsHint" to ("برای متغیر بنویسید {{name}} یا {{name:پیش‌فرض}}؛ هنگام اجرا پرسیده می‌شود." to "Use {{name}} or {{name:default}} for values asked when running."),
        "cmd.confirm" to ("پیش از اجرا تأیید بگیر" to "Ask before running"),
        "cmd.confirmRun" to ("این دستور را در ترمینال اجرا می‌کنید؟" to "Run this command in the terminal?"),
        "cmd.dangerous" to ("هشدار: این دستور ممکن است اطلاعات را پاک یا سرور را متوقف کند:" to "Warning: this command may delete data or stop the server:"),
        "cmd.insert" to ("فقط درج" to "Insert only"),
        "cmd.run" to ("اجرا" to "Run"),
        "cmd.newTerminal" to ("ترمینالی باز نیست؛ یک ترمینال جدید باز می‌شود." to "No terminal is open; a new one will be opened."),
        "cmd.deleteTitle" to ("حذف دستور" to "Delete command"),
        "cmd.deleteBody" to ("«{name}» حذف شود؟" to "Delete “{name}”?"),

        // tunnels
        "tun.empty" to ("تونلی ساخته نشده" to "No tunnels"),
        "tun.emptyHint" to ("با تونل، پورت‌های سرور را روی گوشی (یا برعکس) در دسترس قرار دهید." to "Tunnels make server ports reachable from this phone, or the other way round."),
        "tun.add" to ("تونل جدید" to "New tunnel"),
        "tun.edit" to ("ویرایش تونل" to "Edit tunnel"),
        "tun.local" to ("محلی" to "Local"),
        "tun.remote" to ("معکوس" to "Remote"),
        "tun.dynamic" to ("SOCKS" to "SOCKS"),
        "tun.help.local" to ("پورتی روی این گوشی باز می‌شود که به مقصد از طریق سرور وصل است." to "Opens a port on this phone that reaches the target through the server."),
        "tun.help.remote" to ("پورتی روی سرور باز می‌شود که به مقصد از طریق این گوشی وصل است." to "Opens a port on the server that reaches the target through this phone."),
        "tun.help.dynamic" to ("یک پراکسی SOCKS5 روی این گوشی که ترافیک را از سرور عبور می‌دهد." to "A SOCKS5 proxy on this phone that sends traffic through the server."),
        "tun.bindHost" to ("آدرس شنود" to "Listen address"),
        "tun.targetHost" to ("مقصد" to "Target host"),
        "tun.autoStart" to ("شروع خودکار" to "Start automatically"),
        "tun.autoReconnect" to ("اتصال دوبارهٔ خودکار" to "Reconnect automatically"),
        "tun.conns" to ("{n} اتصال" to "{n} connection(s)"),
        "tun.state.stopped" to ("متوقف" to "Stopped"),
        "tun.state.starting" to ("در حال شروع" to "Starting"),
        "tun.state.running" to ("فعال" to "Running"),
        "tun.state.reconnecting" to ("در حال اتصال دوباره" to "Reconnecting"),
        "tun.state.error" to ("خطا" to "Error"),
        "tun.deleteTitle" to ("حذف تونل" to "Delete tunnel"),
        "tun.deleteBody" to ("«{name}» حذف شود؟" to "Delete “{name}”?"),

        // settings (core)
        "set.transfers" to ("انتقال فایل" to "Transfers"),
        "set.maxConcurrent" to ("انتقال هم‌زمان" to "Simultaneous transfers"),
        "set.conflict" to ("اگر فایل هم‌نام وجود داشت" to "If a file with the same name exists"),
        "set.opt.rename" to ("نام جدید" to "Rename"),
        "set.opt.overwrite" to ("بازنویسی" to "Overwrite"),
        "set.opt.skip" to ("رد کردن" to "Skip"),
        "set.opt.unlimited" to ("بدون محدودیت" to "Unlimited"),
        "set.opt.fixed" to ("ثابت" to "Fixed"),
        "set.opt.smart" to ("هوشمند" to "Smart"),
        "set.verify" to ("بررسی صحت با SHA-256 پس از انتقال" to "Verify with SHA-256 after transfer"),
        "set.autoResume" to ("ادامهٔ خودکار انتقال‌ها پس از باز کردن برنامه" to "Resume transfers when the app starts"),
        "set.termPriority" to ("اولویت با ترمینال" to "Terminal first"),
        "set.termPriorityHelp" to ("هنگام تایپ، سرعت انتقال کمی کم می‌شود تا ترمینال روان بماند." to "Transfers slow down slightly while you type so the terminal stays responsive."),
        "set.uploadLimit" to ("محدودیت سرعت آپلود" to "Upload speed limit"),
        "set.downloadLimit" to ("محدودیت سرعت دانلود" to "Download speed limit"),
        "set.network" to ("شبکه" to "Network"),
        "set.autoReconnect" to ("اتصال دوبارهٔ خودکار" to "Reconnect automatically"),
        "set.adaptiveWeak" to ("تشخیص خودکار اینترنت ضعیف" to "Detect weak internet automatically"),
        "set.adaptiveWeakHelp" to ("وقتی اتصال کند یا ناپایدار است، حالت اینترنت ضعیف خودکار فعال می‌شود." to "Turns on weak internet mode by itself when the connection is slow or unstable."),
        "set.keepAlive" to ("فاصلهٔ Keep-alive" to "Keep-alive interval"),
        "set.connectTimeout" to ("مهلت اتصال" to "Connect timeout"),
        "set.terminal" to ("ترمینال" to "Terminal"),
        "set.scrollback" to ("تعداد خطوط تاریخچه" to "Scrollback lines"),
        "set.pasteWarn" to ("هشدار پیش از چسباندن چندخطی" to "Warn before multi-line paste"),
        "set.editor" to ("ویرایشگر" to "Editor"),
        "set.wordWrap" to ("شکستن خطوط بلند" to "Word wrap"),
        "set.backup" to ("پشتیبان پیش از ذخیره" to "Backup before saving"),
        "set.backupHelp" to ("نسخهٔ قبلی فایل کنار آن روی سرور نگه داشته می‌شود." to "Keeps the previous version next to the file on the server."),
        "set.editorFont" to ("اندازهٔ متن ویرایشگر" to "Editor text size"),
        "set.maxFile" to ("حداکثر حجم فایل برای باز کردن" to "Largest file to open"),
        "set.monitor" to ("مانیتور" to "Monitor"),
        "set.monInterval" to ("فاصلهٔ به‌روزرسانی" to "Refresh interval"),
        "set.monPause" to ("توقف در حالت اینترنت ضعیف" to "Pause in weak internet mode"),
        "set.security" to ("امنیت" to "Security"),
        "set.confirmDelete" to ("تأیید پیش از حذف" to "Confirm before deleting"),
        "set.confirmDestructive" to ("هشدار برای دستورات خطرناک" to "Warn about destructive commands"),
        "set.reset" to ("بازگرداندن تنظیمات پیش‌فرض" to "Restore default settings"),
        "unit.sec" to ("ثانیه" to "s"),

        // errors (extra)
        "err.conflict" to ("فایل روی سرور تغییر کرده است." to "The file changed on the server."),
        "err.too_large" to ("فایل بیش از حد بزرگ است." to "The file is too large."),
        "err.port_in_use" to ("این پورت در حال استفاده است." to "This port is already in use."),
        "err.sudo_required" to ("این کار به دسترسی مدیر (sudo) نیاز دارد." to "This needs administrator (sudo) rights."),
        "err.binary_file" to ("این فایل متنی نیست." to "This is not a text file."),
        "err.decrypt_failed" to ("رمزگشایی ناموفق بود." to "Decryption failed."),
        "err.protocol" to ("پاسخ نامعتبر از سرور." to "Invalid response from the server."),
    )
}
