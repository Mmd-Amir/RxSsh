package app.rxssh.ui

import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import app.rxssh.core.Core
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

@Serializable
private data class CloudStatus(
    val email: String = "",
    val unlocked: Boolean = false,
    val projectUrl: String = "",
    val publishableKey: String = "",
)

@Serializable
private data class CloudResult(val profiles: Int, val conflicts: List<String> = emptyList())

@Composable
internal fun CloudSettings() {
    val scope = rememberCoroutineScope()
    val clipboard = LocalClipboardManager.current
    var status by remember { mutableStateOf<CloudStatus?>(null) }
    var project by remember { mutableStateOf("") }
    var key by remember { mutableStateOf("") }
    var email by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    var phrase by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var message by remember { mutableStateOf("") }
    var conflicts by remember { mutableStateOf(emptyList<String>()) }

    fun run(action: suspend () -> Unit) {
        busy = true
        message = ""
        scope.launch {
            try {
                action()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Toasts.error(e)
            } finally {
                busy = false
            }
        }
    }

    fun sync(resolution: String = "") = run {
        val result = Core.get<CloudResult>("Cloud", "SyncNow", phrase, resolution)
        conflicts = result.conflicts
        if (conflicts.isEmpty()) {
            status = status?.copy(unlocked = true)
            phrase = ""
            message = "${I18n.t("cloud.complete")} (${result.profiles})"
        }
    }

    LaunchedEffect(Unit) {
        try {
            val saved = Core.get<CloudStatus>("Cloud", "Status")
            status = saved
            project = saved.projectUrl
            key = saved.publishableKey
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            status = CloudStatus()
            Toasts.error(e)
        }
    }
    Text(I18n.t("cloud.help"))
    val user = status ?: return
    if (user.email.isEmpty()) {
        val configured = user.projectUrl.isNotEmpty() && project == user.projectUrl && key == user.publishableKey
        Text(I18n.t("cloud.projectHelp"))
        OutlinedTextField(
            value = project, onValueChange = { project = it }, enabled = !busy, singleLine = true,
            label = { Text(I18n.t("cloud.projectUrl")) },
            placeholder = { Text("https://project.supabase.co") },
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
            modifier = Modifier.fillMaxWidth(),
        )
        OutlinedTextField(
            value = key, onValueChange = { key = it }, enabled = !busy, singleLine = true,
            label = { Text(I18n.t("cloud.key")) },
            placeholder = { Text("sb_publishable_…") },
            modifier = Modifier.fillMaxWidth(),
        )
        Button(enabled = !busy && !configured && project.isNotBlank() && key.isNotBlank(), onClick = {
            run {
                val saved = Core.get<CloudStatus>("Cloud", "Configure", project, key)
                status = saved
                project = saved.projectUrl
                key = saved.publishableKey
                message = I18n.t("cloud.configSaved")
            }
        }) { Text(I18n.t("cloud.saveProject")) }
        OutlinedButton(enabled = !busy, onClick = {
            run {
                clipboard.setText(AnnotatedString(Core.get<String>("Cloud", "SetupSQL")))
                message = I18n.t("cloud.sqlCopied")
            }
        }) { Text(I18n.t("cloud.copySQL")) }
        if (configured) {
            OutlinedTextField(
                value = email, onValueChange = { email = it }, enabled = !busy, singleLine = true,
                label = { Text(I18n.t("cloud.email")) },
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email),
                modifier = Modifier.fillMaxWidth(),
            )
            SecretField(password, { password = it }, "cloud.password", !busy)
            val canSignIn = !busy && email.isNotBlank() && password.isNotEmpty()
            Button(enabled = canSignIn, onClick = {
                run {
                    status = Core.get("Cloud", "SignIn", email, password)
                    password = ""
                }
            }) { Text(I18n.t("cloud.signIn")) }
            OutlinedButton(enabled = canSignIn, onClick = {
                run {
                    Core.call("Cloud", "SignUp", email, password)
                    message = I18n.t("cloud.confirmEmail")
                }
            }) { Text(I18n.t("cloud.signUp")) }
        }
    } else {
        Text(user.email)
        Text(user.projectUrl)
        if (!user.unlocked) {
            SecretField(phrase, { phrase = it; conflicts = emptyList() }, "cloud.phrase", !busy)
            Text(I18n.t("cloud.phraseHelp"))
        }
        if (conflicts.isNotEmpty()) {
            Text(I18n.t("cloud.conflicts"))
            conflicts.forEach { Text(it) }
            OutlinedButton(enabled = !busy, onClick = { sync("local") }) { Text(I18n.t("cloud.keepLocal")) }
            OutlinedButton(enabled = !busy, onClick = { sync("cloud") }) { Text(I18n.t("cloud.keepCloud")) }
        }
        Button(enabled = !busy && (user.unlocked || Character.codePointCount(phrase, 0, phrase.length) >= 12), onClick = { sync() }) {
            Text(I18n.t("cloud.sync"))
        }
        OutlinedButton(enabled = !busy, onClick = {
            run {
                Core.call("Cloud", "SignOut")
                status = user.copy(email = "", unlocked = false)
                phrase = ""
                conflicts = emptyList()
            }
        }) { Text(I18n.t("cloud.signOut")) }
    }
    if (busy) Text(I18n.t("cloud.working"))
    if (message.isNotEmpty()) Text(message)
}

@Composable
private fun SecretField(value: String, onChange: (String) -> Unit, label: String, enabled: Boolean) {
    OutlinedTextField(
        value = value, onValueChange = onChange, enabled = enabled, singleLine = true,
        label = { Text(I18n.t(label)) },
        visualTransformation = PasswordVisualTransformation(),
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
        modifier = Modifier.fillMaxWidth(),
    )
}
