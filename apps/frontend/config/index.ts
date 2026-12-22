import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { parseEnv } from 'node:util';

import { defineConfig } from '@tarojs/cli';
import type { IProjectConfig } from '@tarojs/taro/types/compile';
import { WeappTailwindcss } from 'weapp-tailwindcss/webpack';

import devConfig from './dev';
import prodConfig from './prod';

const projectRoot = resolve(__dirname, '..');
type WebpackChain = Parameters<NonNullable<NonNullable<IProjectConfig<'webpack5'>['h5']>['webpackChain']>>[0];

function readLocalEnv() {
    try {
        return parseEnv(readFileSync(resolve(projectRoot, '.env'), 'utf8'));
    } catch (error) {
        if ((error as NodeJS.ErrnoException).code !== 'ENOENT') {
            throw new Error('Unable to read the frontend .env file');
        }
        return {};
    }
}

function readBackendOrigin(localOrigin?: string): string {
    const value = (process.env.WOOD_API_ORIGIN ?? localOrigin)?.trim() || 'http://127.0.0.1:8080';
    const url = URL.parse(value);
    if (!url || !['http:', 'https:'].includes(url.protocol) || url.username || url.password || value.replace(/\/+$/, '') !== url.origin) {
        throw new Error('WOOD_API_ORIGIN must be an HTTP(S) origin without a path, query, or credentials');
    }
    return url.origin;
}

export default defineConfig<'webpack5'>((merge) => {
    const localEnv = readLocalEnv();
    const backendOrigin = readBackendOrigin(localEnv.WOOD_API_ORIGIN);
    const isH5 = process.env.TARO_ENV === 'h5';

    const registerTailwind = (chain: WebpackChain) => {
        chain.plugin('weapp-tailwindcss').use(WeappTailwindcss, [
            {
                cssEntries: [resolve(projectRoot, 'src/app.css')],
                // Only the app entry needs the generated utilities. Keep route CSS independent.
                ...(isH5 ? { cssMatcher: (name: string) => /(^|\/)app\.css$/.test(name) } : {}),
                cssOptions: { rem2rpx: true }
            }
        ]);
    };

    const config: IProjectConfig<'webpack5'> = {
        projectName: 'wood-learn',
        designWidth: 750,
        deviceRatio: { 640: 2.34 / 2, 750: 1, 375: 2, 828: 1.81 / 2 },
        sourceRoot: 'src',
        outputRoot: isH5 ? 'dist/h5' : 'dist/weapp',
        framework: isH5 ? 'preact' : 'react',
        compiler: {
            type: 'webpack5',
            // Taro 4.1.11 的预编译会使当前锁定版本的 Webpack watch 启动失败。
            prebundle: { enable: false }
        },
        alias: { '@': resolve(projectRoot, 'src') },
        defineConstants: { API_ORIGIN: JSON.stringify(isH5 ? '' : backendOrigin) },
        mini: {
            webpackChain: registerTailwind
        },
        h5: {
            publicPath: '/',
            router: { mode: 'browser' },
            // Tailwind's rem scale should stay consistent across mobile and desktop H5 viewports.
            postcss: {
                pxtransform: { enable: true, config: { baseFontSize: 16, minRootSize: 16, maxRootSize: 16 } }
            },
            webpackChain(chain) {
                registerTailwind(chain);
                if (process.env.NODE_ENV === 'production') {
                    // Taro 默认仅拆入口。将按路由加载的页面一起分析，避免重复打包公共模块。
                    chain.optimization.splitChunks({
                        chunks: 'all',
                        minSize: 10000,
                        cacheGroups: {
                            defaultVendors: false,
                            default: { minChunks: 2, reuseExistingChunk: true }
                        }
                    });
                }
            },
            devServer: {
                port: 10086,
                proxy: {
                    '/api': { target: backendOrigin, changeOrigin: true },
                    '/health': { target: backendOrigin, changeOrigin: true }
                }
            }
        }
    };

    const devHost = (process.env.WOOD_H5_HOST ?? localEnv.WOOD_H5_HOST)?.trim() || '127.0.0.1';
    return merge({}, config, process.env.NODE_ENV === 'development' ? devConfig(devHost) : prodConfig);
});
