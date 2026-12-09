pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Hyprland
import qs.common
import qs.services

// State and CLI bridge of the quick prompt panel. `zenda dory` owns the Dory
// connection; this service keeps the current thread, the catalogs and the
// streaming answer, and exposes the IPC target used by `zenda quickprompt`.
Singleton {
    id: root

    readonly property string binaryPath: Quickshell.env("ZENDA_BIN") || "zenda"

    // Text the panel starts with after opening from the launcher prefix.
    property string initialText: ""
    property var messages: []
    // Tool activity of the turn in progress, shown dimmed under the answer.
    property var activity: []
    property string threadId: ""
    property string threadUrl: ""
    property bool streaming: false
    property bool stopping: false
    property string error: ""
    property string lastStatus: ""
    // Drops events of a turn discarded with reset().
    property bool discarding: false

    property string provider: ""
    property string model: ""
    property string effort: ""
    property string projectId: ""

    property var models: []
    property var projects: []
    property bool modelsLoaded: false
    property bool projectsLoaded: false
    property bool settingsLoaded: false

    // ready, unconfigured or unreachable; empty until the first status read.
    property string statusMode: ""
    property string statusError: ""
    property string statusUrl: ""
    property string statusNode: ""

    property string tokenNotice: ""
    property bool tokenNoticeIsError: false
    property string pendingToken: ""
    property string pendingPrompt: ""

    readonly property bool open: OverlayService.currentPanel === "quickprompt"
    // The conversation stays folded under the composer until the user unfolds
    // it; the choice survives closing and reopening the panel.
    property bool expanded: false
    // A reply that finished while the panel was closed and has not been seen
    // yet. The bar shows it until the panel opens or the user dismisses it.
    property bool unseen: false
    // "completed", "failed" or "interrupted" for the unseen reply.
    property string unseenStatus: ""
    // True while a reply is running or finished unseen with the panel closed.
    readonly property bool noticeVisible: (root.streaming && !root.open) || root.unseen
    signal replyFinished(string status)
    onOpenChanged: if (root.open) root.unseen = false
    readonly property bool hasConversation: root.messages.length > 0
    readonly property string lastReply: {
        for (let index = root.messages.length - 1; index >= 0; index--) {
            if (root.messages[index].role === "assistant") return root.messages[index].text;
        }
        return "";
    }

    readonly property var modelEntries: {
        const entries = [];
        for (const providerEntry of root.models) {
            for (const modelEntry of (providerEntry.models || [])) {
                entries.push({
                    provider: providerEntry.provider,
                    providerName: providerEntry.name || providerEntry.provider,
                    slug: modelEntry.slug,
                    name: modelEntry.name || modelEntry.slug,
                    label: (providerEntry.name || providerEntry.provider) + " › " + (modelEntry.name || modelEntry.slug),
                    efforts: modelEntry.efforts || []
                });
            }
        }
        return entries;
    }
    readonly property var modelLabels: root.modelEntries.map(entry => entry.label)
    readonly property var providerLabels: root.models.map(entry => entry.name || entry.provider)
    readonly property var providerModelEntries: root.modelEntries.filter(entry => entry.provider === root.provider)
    readonly property var providerModelLabels: root.providerModelEntries.map(entry => entry.name)
    readonly property var currentModel: root.modelEntries.find(entry => entry.provider === root.provider && entry.slug === root.model) ?? null
    readonly property string selectedModelLabel: root.currentModel?.label ?? ""
    readonly property string selectedModelName: root.currentModel?.name ?? ""
    readonly property string selectedProviderLabel: root.models.find(entry => entry.provider === root.provider)?.name
        ?? root.models.find(entry => entry.provider === root.provider)?.provider ?? ""

    function effortLabel(value) {
        const labels = { low: "Bajo", medium: "Medio", high: "Alto", xhigh: "Muy alto", max: "Máximo" };
        if (labels[value]) return labels[value];
        return String(value).charAt(0).toUpperCase() + String(value).slice(1);
    }
    readonly property var effortEntries: [{
            label: "Por defecto",
            value: ""
        }].concat((root.currentModel?.efforts || []).map(value => ({
                label: root.effortLabel(value),
                value: value
            })))
    readonly property var effortLabels: root.effortEntries.map(entry => entry.label)
    readonly property string selectedEffortLabel: root.effortEntries.find(entry => entry.value === root.effort)?.label ?? ""

    readonly property var projectEntries: [{
            label: "Sin proyecto",
            value: ""
        }].concat(root.projects.map(project => ({
                label: project.name || project.slug || project.id,
                value: project.id
            })))
    readonly property var projectLabels: root.projectEntries.map(entry => entry.label)
    readonly property string selectedProjectLabel: root.projectEntries.find(entry => entry.value === root.projectId)?.label ?? "Sin proyecto"

    readonly property string statusNotice: root.statusMode === "unconfigured"
        ? "Dory no está configurado. Añade la URL y el token en Ajustes → Dory."
        : root.statusMode === "unreachable"
            ? "No se puede conectar con Dory" + (root.statusError ? ": " + root.statusError : ".")
            : ""
    readonly property color statusColor: root.statusMode === "ready" ? Theme.colors.success
        : root.statusMode === "unconfigured" ? Theme.colors.warning
        : root.statusMode === "unreachable" ? Theme.colors.error : Theme.colors.overlay
    readonly property string statusLabel: root.statusMode === "ready"
        ? (root.statusNode || root.statusUrl || "Conectado")
        : root.statusMode === "unconfigured" ? "Sin configurar"
        : root.statusMode === "unreachable" ? "Sin conexión" : ""

    function openWith(text, screenName) {
        root.initialText = String(text || "");
        root.error = "";
        root.unseen = false;
        // Like the launcher, it opens on the monitor that has the focus.
        OverlayService.setCurrentPanel("quickprompt", screenName || root.focusedScreen());
        root.refresh(false);
    }

    // Shows the unseen reply: opens the panel with the conversation unfolded.
    function showReply(screenName) {
        root.expanded = true;
        root.openWith("", screenName);
    }

    function dismissReply() {
        root.unseen = false;
    }

    // First lines of a Markdown reply as plain text, for previews.
    function plainPreview(text, limit) {
        const plain = String(text || "")
            .replace(/```[\s\S]*?```/g, " ")
            .replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1")
            .replace(/[*_`#>~|]/g, "")
            .replace(/\s+/g, " ")
            .trim();
        return plain.length > limit ? plain.slice(0, limit - 1).trim() + "…" : plain;
    }

    function focusedScreen() {
        return Hyprland.focusedMonitor?.name ?? "";
    }

    // Open on another monitor, the toggle moves the panel to the focused one
    // instead of closing it.
    function toggle() {
        if (root.open && OverlayService.currentScreen === root.focusedScreen()) root.close();
        else root.openWith("");
    }

    function close() {
        if (root.open) OverlayService.closeCurrentPanel();
    }

    // Reads the saved choices once the settings singleton has loaded.
    function loadSettings() {
        if (!ZendaSettings.configLoaded) return;
        if (!root.settingsLoaded) {
            root.settingsLoaded = true;
            root.provider = ZendaSettings.values.ZENDA_QUICKPROMPT_PROVIDER || "";
            root.model = ZendaSettings.values.ZENDA_QUICKPROMPT_MODEL || "";
            root.effort = ZendaSettings.values.ZENDA_QUICKPROMPT_EFFORT || "";
            root.projectId = ZendaSettings.values.ZENDA_QUICKPROMPT_PROJECT || "";
        }
        root.applyDefaults();
    }

    // Picks the first enabled model when nothing was saved or the choice is gone.
    function applyDefaults() {
        if (root.modelEntries.length === 0) return;
        if (!root.currentModel) {
            const first = root.modelEntries[0];
            root.provider = first.provider;
            root.model = first.slug;
            root.effort = "";
        }
        if (root.projects.length > 0 && root.projectId !== ""
                && !root.projects.some(project => project.id === root.projectId)) {
            root.projectId = "";
        }
    }

    function saveSelection() {
        ZendaSettings.save({
            ZENDA_QUICKPROMPT_PROVIDER: root.provider,
            ZENDA_QUICKPROMPT_MODEL: root.model,
            ZENDA_QUICKPROMPT_EFFORT: root.effort,
            ZENDA_QUICKPROMPT_PROJECT: root.projectId
        }, "Preferencias del prompt rápido guardadas");
    }

    function chooseModel(label) {
        const entry = root.modelEntries.find(candidate => candidate.label === label);
        if (!entry) return;
        root.provider = entry.provider;
        root.model = entry.slug;
        root.effort = "";
        root.saveSelection();
    }

    function chooseProvider(label) {
        const providerEntry = root.models.find(candidate => (candidate.name || candidate.provider) === label);
        if (!providerEntry) return;
        root.provider = providerEntry.provider;
        root.model = providerEntry.models?.[0]?.slug ?? "";
        root.effort = "";
        root.saveSelection();
    }

    function chooseModelName(label) {
        const entry = root.providerModelEntries.find(candidate => candidate.name === label);
        if (!entry) return;
        root.model = entry.slug;
        root.effort = "";
        root.saveSelection();
    }

    function chooseEffort(label) {
        const entry = root.effortEntries.find(candidate => candidate.label === label);
        if (!entry) return;
        root.effort = entry.value;
        root.saveSelection();
    }

    function chooseModelEntry(provider, slug, effort) {
        const entry = root.modelEntries.find(candidate => candidate.provider === provider && candidate.slug === slug);
        if (!entry) return;
        root.provider = entry.provider;
        root.model = entry.slug;
        root.effort = entry.efforts.indexOf(effort) !== -1 ? effort : "";
        root.saveSelection();
    }

    function chooseProjectId(id) {
        if (id !== "" && !root.projects.some(project => project.id === id)) return;
        root.projectId = id;
        root.saveSelection();
    }

    function chooseProject(label) {
        const entry = root.projectEntries.find(candidate => candidate.label === label);
        if (!entry) return;
        root.projectId = entry.value;
        root.saveSelection();
    }

    // Reads status, models and projects, reusing the catalogs already loaded.
    function refresh(force) {
        if (force) {
            root.modelsLoaded = false;
            root.projectsLoaded = false;
        }
        if (!statusProcess.running) statusProcess.running = true;
        if (!modelsProcess.running && !root.modelsLoaded) modelsProcess.running = true;
        if (!projectsProcess.running && !root.projectsLoaded) projectsProcess.running = true;
    }

    function send(text) {
        const prompt = String(text || "").trim();
        if (prompt === "" || root.streaming || sendProcess.running) return false;
        if (root.provider === "" || root.model === "") {
            root.error = "Elige un proveedor y un modelo antes de enviar.";
            return false;
        }
        root.error = "";
        root.lastStatus = "";
        root.discarding = false;
        root.activity = [];
        root.messages = root.messages.concat([
            { role: "user", text: prompt },
            { role: "assistant", text: "" }
        ]);
        const command = [root.binaryPath, "dory", "send", "--provider", root.provider, "--model", root.model];
        if (root.effort !== "") command.push("--effort", root.effort);
        if (root.projectId !== "") command.push("--project", root.projectId);
        if (root.threadId !== "") command.push("--thread", root.threadId);
        root.pendingPrompt = prompt;
        root.streaming = true;
        sendProcess.command = command;
        sendProcess.stdinEnabled = true;
        sendProcess.running = true;
        return true;
    }

    function stop() {
        if (!root.streaming || root.stopping || root.threadId === "" || interruptProcess.running) return;
        root.stopping = true;
        interruptProcess.command = [root.binaryPath, "dory", "interrupt", root.threadId];
        interruptProcess.running = true;
    }

    // Starts a new conversation. A running answer is interrupted and its events
    // are discarded so they cannot leak into the new thread.
    function reset() {
        if (root.streaming) {
            root.discarding = true;
            root.stop();
        }
        root.messages = [];
        root.activity = [];
        root.expanded = false;
        root.unseen = false;
        root.threadId = "";
        root.threadUrl = "";
        root.streaming = false;
        root.stopping = false;
        root.error = "";
        root.lastStatus = "";
    }

    function appendDelta(text) {
        const messages = root.messages.slice();
        for (let index = messages.length - 1; index >= 0; index--) {
            if (messages[index].role === "assistant") {
                messages[index] = Object.assign({}, messages[index], {
                    text: messages[index].text + text
                });
                root.messages = messages;
                return;
            }
        }
    }

    function handleEvent(line) {
        const raw = line.trim();
        if (raw === "") return;
        let event;
        try {
            event = JSON.parse(raw);
        } catch (error) {
            console.warn("QuickPrompt: evento no válido:", raw);
            return;
        }
        if (root.discarding && event.type !== "done") return;
        switch (event.type) {
        case "thread":
            root.threadId = event.id || "";
            root.threadUrl = event.url || "";
            break;
        case "delta":
            if (event.text) root.appendDelta(event.text);
            break;
        case "tool":
            root.activity = root.activity.concat([{
                    name: event.name || "",
                    title: event.title || ""
                }]);
            break;
        case "done":
            root.streaming = false;
            root.stopping = false;
            root.discarding = false;
            root.lastStatus = event.status || "";
            if (root.lastStatus === "failed" && root.error === "")
                root.error = "Dory no pudo completar la respuesta.";
            if (!root.open && root.lastStatus !== "interrupted") {
                root.unseenStatus = root.error !== "" ? "failed" : root.lastStatus;
                root.unseen = true;
                root.replyFinished(root.unseenStatus);
            }
            break;
        case "error":
            root.error = event.message || "Dory devolvió un error.";
            break;
        }
    }

    function saveToken(token) {
        if (tokenProcess.running) return;
        root.pendingToken = String(token || "").trim();
        root.tokenNotice = "";
        root.tokenNoticeIsError = false;
        tokenProcess.command = [root.binaryPath, "dory", "token", "set"];
        tokenProcess.stdinEnabled = true;
        tokenProcess.running = true;
    }

    Component.onCompleted: root.loadSettings()
    Connections {
        target: ZendaSettings
        function onConfigLoadedChanged() { root.loadSettings(); }
    }

    Process {
        id: statusProcess
        command: [root.binaryPath, "dory", "status"]
        stdout: StdioCollector {
            id: statusOutput
        }
        onExited: exitCode => {
            if (exitCode !== 0) {
                root.statusMode = "unreachable";
                root.statusError = "no se pudo ejecutar `zenda dory status`";
                return;
            }
            try {
                const data = JSON.parse(statusOutput.text);
                root.statusUrl = data.url || "";
                root.statusNode = data.node || "";
                root.statusError = data.error || "";
                root.statusMode = !data.configured ? "unconfigured"
                    : !data.reachable ? "unreachable" : "ready";
            } catch (error) {
                root.statusMode = "unreachable";
                root.statusError = "respuesta de estado no válida";
            }
        }
    }

    Process {
        id: modelsProcess
        command: [root.binaryPath, "dory", "models"]
        stdout: StdioCollector {
            id: modelsOutput
        }
        onExited: exitCode => {
            if (exitCode !== 0) return;
            try {
                const data = JSON.parse(modelsOutput.text);
                if (!Array.isArray(data)) return;
                root.models = data;
                root.modelsLoaded = true;
                root.applyDefaults();
            } catch (error) {
                console.warn("QuickPrompt: catálogo de modelos no válido");
            }
        }
    }

    Process {
        id: projectsProcess
        command: [root.binaryPath, "dory", "projects"]
        stdout: StdioCollector {
            id: projectsOutput
        }
        onExited: exitCode => {
            if (exitCode !== 0) return;
            try {
                const data = JSON.parse(projectsOutput.text);
                if (!Array.isArray(data)) return;
                root.projects = data;
                root.projectsLoaded = true;
                root.applyDefaults();
            } catch (error) {
                console.warn("QuickPrompt: catálogo de proyectos no válido");
            }
        }
    }

    Process {
        id: sendProcess
        stdinEnabled: false
        stdout: SplitParser {
            onRead: line => root.handleEvent(line)
        }
        stderr: SplitParser {
            onRead: line => console.log("[zenda dory] " + line)
        }
        onStarted: {
            sendProcess.write(root.pendingPrompt);
            sendProcess.stdinEnabled = false;
            root.pendingPrompt = "";
        }
        onExited: exitCode => {
            const wasStreaming = root.streaming;
            root.streaming = false;
            root.stopping = false;
            if (root.discarding) {
                root.discarding = false;
                return;
            }
            if (wasStreaming && exitCode !== 0 && root.error === "")
                root.error = "No se pudo completar la respuesta de Dory.";
        }
    }

    Process {
        id: interruptProcess
        stdout: StdioCollector {}
        stderr: StdioCollector {
            id: interruptErrors
        }
        onExited: exitCode => {
            root.stopping = false;
            if (exitCode !== 0)
                root.error = interruptErrors.text.trim() || "No se pudo detener la respuesta.";
        }
    }

    Process {
        id: tokenProcess
        stdinEnabled: false
        stdout: StdioCollector {}
        stderr: StdioCollector {
            id: tokenErrors
        }
        onStarted: {
            tokenProcess.write(root.pendingToken);
            tokenProcess.stdinEnabled = false;
            root.pendingToken = "";
        }
        onExited: exitCode => {
            root.tokenNoticeIsError = exitCode !== 0;
            root.tokenNotice = exitCode === 0 ? "Token guardado" : (tokenErrors.text.trim() || "No se pudo guardar el token");
            if (exitCode === 0) root.refresh(true);
        }
    }

    IpcHandler {
        target: "quickprompt"

        function toggle() { root.toggle(); }
        function open(text: string) { root.openWith(text, ""); }
        function close() { root.close(); }
    }
}
