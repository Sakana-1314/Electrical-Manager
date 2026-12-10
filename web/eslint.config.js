import js from '@eslint/js'
import prettier from '@vue/eslint-config-prettier'
import vue from 'eslint-plugin-vue'
import globals from 'globals'
import tseslint from 'typescript-eslint'

export default tseslint.config(
  { ignores: ['dist', 'coverage', 'src/api/generated.ts', 'src/api/generated.raw.ts'] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  ...vue.configs['flat/recommended'],
  prettier,
  { languageOptions: { globals: globals.browser } },
  {
    // 构建脚本与 Vite 配置运行在 Node 里（process / child_process 等）
    files: ['scripts/**/*.mjs', 'vite.config.ts'],
    languageOptions: { globals: globals.node },
  },
  {
    files: ['**/*.vue'],
    languageOptions: { parserOptions: { parser: tseslint.parser } },
    rules: {
      'vue/multi-word-component-names': 'off',
      // 输出编码兜底：模板一律走文本插值 / 输入框 value，禁止 v-html 把后端文本当 HTML 解析。
      'vue/no-v-html': 'error',
    },
  },
)
