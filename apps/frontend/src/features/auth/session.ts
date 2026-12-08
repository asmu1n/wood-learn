import Taro from '@tarojs/taro';

import { request } from '@/lib/api/client';
import { ApiError } from '@/lib/api/response';

import { createSessionManager, type Session } from './session-manager';

const storageKey = `wood-learn:session:v1:${API_ORIGIN}`;

async function loginWithWeChat(): Promise<Session> {
    if (Taro.getEnv() !== Taro.ENV_TYPE.WEAPP) {
        throw new ApiError('business', '请在微信小程序中登录后开始答题', { code: 40100 });
    }

    const result = await Taro.login().catch(() => {
        throw new ApiError('network', '无法获取微信登录凭证，请重试');
    });
    if (!result.code) {
        throw new ApiError('business', '微信未返回登录凭证，请重试', { code: 40100 });
    }

    return request<Session>('/api/auth/wechat/login', { method: 'POST', data: { code: result.code } });
}

export const { withSession, currentUserId } = createSessionManager({
    login: loginWithWeChat,
    read() {
        try {
            return Taro.getStorageSync<unknown>(storageKey);
        } catch {
            return undefined;
        }
    },
    write(value) {
        try {
            if (value) {
                Taro.setStorageSync(storageKey, value);
            } else {
                Taro.removeStorageSync(storageKey);
            }
        } catch {
            // 当前会话仍可在内存中使用。
        }
    }
});
