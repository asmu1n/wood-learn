import { Image, Text, View } from '@tarojs/components';
import { useState } from 'react';

import { cn } from '@/lib/cn';

export function Avatar({ avatarUrl, nickname, small = false }: { avatarUrl?: string; nickname?: string; small?: boolean }) {
    const [unavailable, setUnavailable] = useState('');
    const size = small ? 'h-7 w-7 text-sm' : 'h-20 w-20 text-2xl';
    const shape = cn('shrink-0 rounded-full border border-solid border-line', size);
    return avatarUrl && avatarUrl !== unavailable ? (
        <Image className={shape} src={avatarUrl} mode="aspectFill" onError={() => setUnavailable(avatarUrl)} />
    ) : (
        <View className={cn('flex items-center justify-center bg-accent-soft font-extrabold text-accent-ink', shape)}>
            <Text>{Array.from(nickname?.trim() ?? '')[0] || (small ? '鱼' : '🎓')}</Text>
        </View>
    );
}
