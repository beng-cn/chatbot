// ===== 配置 =====
const API_URL = '/api/chat';

// ===== 状态 =====
let sessionId = localStorage.getItem('chat_session_id') || '';
let isStreaming = false;

// ===== DOM 元素 =====
const chatArea = document.getElementById('chatArea');
const messageInput = document.getElementById('messageInput');
const sendBtn = document.getElementById('sendBtn');
const newChatBtn = document.getElementById('newChatBtn');
const welcomeMessage = document.getElementById('welcomeMessage');
const charCount = document.getElementById('charCount');

// ===== 初始化 =====
document.addEventListener('DOMContentLoaded', () => {
    // 自动调整文本框高度
    messageInput.addEventListener('input', () => {
        autoResize();
        updateCharCount();
    });

    // Enter 发送，Shift+Enter 换行
    messageInput.addEventListener('keydown', (e) => {
        if (e.key === 'Enter' && !e.shiftKey) {
            e.preventDefault();
            sendMessage();
        }
    });

    // 发送按钮
    sendBtn.addEventListener('click', sendMessage);

    // 新建会话按钮
    newChatBtn.addEventListener('click', newChat);

    // 页面加载后自动聚焦输入框
    messageInput.focus();
});

// ===== 功能函数 =====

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

    // 清空输入框
    messageInput.value = '';
    messageInput.style.height = 'auto';
    updateCharCount();

    // 隐藏欢迎页
    if (welcomeMessage) {
        welcomeMessage.style.display = 'none';
    }

    // 添加用户消息气泡
    addMessage('user', message);

    // 添加助手消息占位
    const assistantMsg = addMessage('assistant', '');

    // 流式传输期间禁用输入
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

        // 读取 SSE 流
        const reader = response.body.getReader();
        const decoder = new TextDecoder();
        let buffer = '';
        let fullText = '';

        while (true) {
            const { done, value } = await reader.read();
            if (done) break;

            buffer += decoder.decode(value, { stream: true });

            // 处理完整的 SSE 事件
            const lines = buffer.split('\n');
            buffer = lines.pop() || ''; // 保留不完整的行在 buffer 中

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
                    // 跳过格式错误的 JSON
                }
            }
        }
    } catch (err) {
        console.error('聊天请求出错:', err);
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
    roleLabel.textContent = role === 'user' ? '你' : 'AI';

    const contentDiv = document.createElement('div');
    contentDiv.className = 'message-content';

    if (role === 'assistant' && content === '') {
        // 等待回复时显示加载动画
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
        // 配置 marked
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
    // 重新添加欢迎信息
    const welcome = document.createElement('div');
    welcome.className = 'welcome';
    welcome.id = 'welcomeMessage';
    welcome.innerHTML = `
        <div class="welcome-icon">🤖</div>
        <h2>你好！我是 AI 助手</h2>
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
