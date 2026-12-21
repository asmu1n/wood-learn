import Taro from '@tarojs/taro';

import { formatUUID, isResourceId } from './uuid';
import type { FrozenAttempt } from './types';

export async function newAttemptKey() {
    const bytes =
        Taro.getEnv() === Taro.ENV_TYPE.WEAPP
            ? new Uint8Array((await Taro.getRandomValues({ length: 16 })).randomValues)
            : globalThis.crypto.getRandomValues(new Uint8Array(16));
    return formatUUID(bytes);
}

function attemptKey(userId: string, quizId: string) {
    return `wood-learn:attempt:v1:${API_ORIGIN}:${userId}:${quizId}`;
}

export function readAttempt(userId: string, quizId: string) {
    try {
        const saved = Taro.getStorageSync<FrozenAttempt | ''>(attemptKey(userId, quizId));
        if (saved && isResourceId(saved.key) && Array.isArray(saved.answers)) {
            return saved;
        }
    } catch {
        return undefined;
    }
}

export function saveAttempt(userId: string, quizId: string, attempt: FrozenAttempt) {
    Taro.setStorageSync(attemptKey(userId, quizId), attempt);
}

export function clearAttempt(userId: string, quizId: string) {
    Taro.removeStorageSync(attemptKey(userId, quizId));
}
