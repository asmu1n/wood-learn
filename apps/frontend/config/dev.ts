import type { UserConfigExport } from '@tarojs/cli';

export default function devConfig(host: string): UserConfigExport<'webpack5'> {
    return { h5: { devServer: { host } } };
}
