const THINK_TAG_RE = /<think\s*>|<\/think\s*>/gi;
const TAG_PREFIXES = ['<think>', '</think>'];
const AGENT_IMAGE_PREFIX = '/api/v1/files/images/';

function stripPartialTagSuffix(text) {
  const lower = text.toLowerCase();
  for (let i = 0; i < TAG_PREFIXES.length; i += 1) {
    const tag = TAG_PREFIXES[i];
    for (let len = tag.length - 1; len >= 1; len -= 1) {
      if (lower.endsWith(tag.slice(0, len))) {
        return text.slice(0, text.length - len);
      }
    }
  }
  return text;
}

/**
 * 把助手内容拆成思考过程与可见正文。
 * 规则：`<think>` 开始折叠，`</think>` 才结束；开始后重复出现的 `<think>` 忽略，直到遇到 `</think>`。
 * 流式输出尚未出现 `</think>` 时，后续全部内容都归入思考过程。
 */
function splitThinkContent(content, streaming) {
  let source = content || '';
  if (streaming) source = stripPartialTagSuffix(source);
  const visibleParts = [];
  const thinkingParts = [];
  let currentThinking = '';
  let inside = false;
  let lastIndex = 0;

  const flushThinking = () => {
    const value = currentThinking.trim();
    if (value) thinkingParts.push(value);
    currentThinking = '';
  };

  THINK_TAG_RE.lastIndex = 0;
  let match = THINK_TAG_RE.exec(source);
  while (match !== null) {
    const text = source.slice(lastIndex, match.index);
    if (inside) currentThinking += text;
    else visibleParts.push(text);
    if (match[0].startsWith('</')) {
      if (inside) {
        flushThinking();
        inside = false;
      }
    } else {
      inside = true;
    }
    lastIndex = THINK_TAG_RE.lastIndex;
    match = THINK_TAG_RE.exec(source);
  }

  const tail = source.slice(lastIndex);
  if (inside) {
    currentThinking += tail;
    flushThinking();
  } else {
    visibleParts.push(tail);
  }

  const thinking = thinkingParts.join('\n\n');
  return {
    thinking,
    visible: visibleParts.join(''),
    hasThinking: thinking.length > 0,
  };
}

/**
 * 把工具结果里的后端图片地址（/api/v1/files/images/<id>）改写成当前接口线路的绝对地址。
 * 小程序 <image> 组件不能直接加载相对路径。
 */
function resolveAgentImageUrls(content, apiBaseUrl) {
  const text = content || '';
  const base = String(apiBaseUrl || '')
    .trim()
    .replace(/\/+$/, '');
  if (!base || text.indexOf(AGENT_IMAGE_PREFIX) < 0) return text;
  return text.split(AGENT_IMAGE_PREFIX).join(`${base}/files/images/`);
}

module.exports = { splitThinkContent, resolveAgentImageUrls };
