// ===== Configuration =====
const API_URL = '/api/chat';

// ===== State =====
let sessionId = localStorage.getItem('chat_session_id') || '';
let isStreaming = false;

// ===== DOM Elements =====
const chatArea = document.getElementById('chatArea');
const messageInput = document.getElementById('messageInput');
const sendBtn = document.getElementById('sendBtn');
const newChatBtn = document.getElementById('newChatBtn');
const welcomeMessage = document.getElementById('welcomeMessage');
const charCount = document.getElementById('charCount');

// ===== Initialize =====
document.addEventListener('DOMContentLoaded', () => {
    // Auto-resize textarea
    messageInput.addEventListener('input', () => {
        autoResize();
        updateCharCount();
    });

    // Send on Enter (Shift+Enter for newline)
    messageInput.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' && !e.shiftKey) {
            e.preventDefault();
            sendMessage();
        }
    });

    // Send button
    sendBtn.addEventListener('click', sendMessage);

    // New chat button
    newChatBtn.addEventListener('click', newChat);

    // Focus input on load
    messageInput.focus();
});

// ===== Functions =====

function autoResize() {
    messageInput.style.height = 'auto';
    messageInput.style.height = Math.min(messageInput.scrollHeight, 150) + 'px';
}

function updateCharCount() {
    const len = messageInput.value.length;
    charCount.textContent = `${len} / 4000`;
    charCount.style.color = len > 3800 ? '#ef4444' : '';
}

async function sendMessage() {
    const message = messageInput.value.trim();
    if (!message || isStreaming) return;

    // Clear input
    messageInput.value = '';
    messageInput.style.height = 'auto';
    updateCharCount();

    // Hide welcome
    if (welcomeMessage) {
        welcomeMessage.style.display = 'none';
    }

    // Add user message bubble
    addMessage('user', message);

    // Add assistant message placeholder
    const assistantMsg = addMessage('assistant', '');

    // Disable input while streaming
    setStreaming(true);

    try {
        const response = await fetch(API_URL, {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                'X-Session-Id': sessionId,
            },
            body: JSON.stringify({
                message: message,
                session_id: sessionId,
            }),
        });

        if (!response.ok) {
            const text = await response.text();
            throw new Error(`HTTP ${response.status}: ${text}`);
        }

        // Read SSE stream
        const reader = response.body.getReader();
        const decoder = new TextDecoder();
        let buffer = '';
        let fullText = '';

        while (true) {
            const { done, value } = await reader.read();
            if (done) break;

            buffer += decoder.decode(value, { stream: true });

            // Process complete SSE events
            const lines = buffer.split('\n');
            buffer = lines.pop() || ''; // keep incomplete line in buffer

            for (const line of lines) {
                if (!line.startsWith('data: ')) continue;
                const data = line.slice(6);

                try {
                    const event = JSON.parse(data);

                    if (event.type === 'delta') {
                        fullText += event.content;
                        updateMessageContent(assistantMsg, fullText);
                    } else if (event.type === 'done') {
                        if (event.session_id) {
                            sessionId = event.session_id;
                            localStorage.setItem('chat_session_id', sessionId);
                        }
                        updateMessageContent(assistantMsg, fullText);
                    } else if (event.type === 'error') {
                        updateMessageContent(assistantMsg, `❌ 错误: ${event.error}`);
                    }
                } catch (e) {
                    // Skip malformed JSON
                }
            }
        }
    } catch (err) {
        console.error('Chat error:', err);
        updateMessageContent(assistantMsg, `❌ 请求失败: ${err.message}`);
    } finally {
        setStreaming(false);
        messageInput.focus();
    }
}

function addMessage(role, content) {
    const div = document.createElement('div');
    div.className = `message ${role}`;

    const roleLabel = document.createElement('div');
    roleLabel.className = 'message-role';
    roleLabel.textContent = role === 'user' ? '你' : 'Claude';

    const contentDiv = document.createElement('div');
    contentDiv.className = 'message-content';

    if (role === 'assistant' && content === '') {
        // Show loading dots while waiting
        contentDiv.innerHTML = '<div class="loading-dots"><span></span><span></span><span></span></div>';
    } else {
        contentDiv.innerHTML = role === 'assistant' ? renderMarkdown(content) : escapeHtml(content);
    }

    div.appendChild(roleLabel);
    div.appendChild(contentDiv);
    chatArea.appendChild(div);

    scrollToBottom();
    return contentDiv;
}

function updateMessageContent(contentDiv, text) {
    if (text === '') {
        contentDiv.innerHTML = '<div class="loading-dots"><span></span><span></span><span></span></div>';
    } else {
        contentDiv.innerHTML = renderMarkdown(text);
    }
    scrollToBottom();
}

function renderMarkdown(text) {
    if (typeof marked === 'undefined') {
        return escapeHtml(text).replace(/\n/g, '<br>');
    }
    try {
        // Configure marked
        marked.setOptions({
            breaks: true,
            gfm: true,
        });
        return marked.parse(text);
    } catch (e) {
        return escapeHtml(text).replace(/\n/g, '<br>');
    }
}

function setStreaming(streaming) {
    isStreaming = streaming;
    sendBtn.disabled = streaming;
    messageInput.disabled = streaming;
    if (streaming) {
        sendBtn.style.opacity = '0.5';
    } else {
        sendBtn.style.opacity = '1';
    }
}

function newChat() {
    if (isStreaming) return;
    sessionId = '';
    localStorage.removeItem('chat_session_id');
    chatArea.innerHTML = '';
    // Re-add welcome message
    const welcome = document.createElement('div');
    welcome.className = 'welcome';
    welcome.id = 'welcomeMessage';
    welcome.innerHTML = `
        <div class="welcome-icon">🤖</div>
        <h2>你好！我是 Claude</h2>
        <p>我可以回答问题、编写代码、分析数据、翻译语言等等。请在下方输入你的问题。</p>
    `;
    chatArea.appendChild(welcome);
    messageInput.focus();
}

function scrollToBottom() {
    chatArea.scrollTop = chatArea.scrollHeight;
}

function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
}
