import { Image, Text, View } from '@tarojs/components';
import { useState } from 'react';

import { cn } from '@/lib/cn';

export function Avatar({ avatarUrl, nickname, small = false }: { avatarUrl?: string; nickname?: string; small?: boolean }) {
    const [unavailable, setUnavailable] = useState('');
    const shape = cn(
        'flex items-center justify-center shrink-0 rounded-full bg-spot text-contrast font-black',
        small ? 'size-7 text-sm rule border-rule' : 'w-[74%] h-[74%] text-2xl'
    );
    return avatarUrl && avatarUrl !== unavailable ? (
        <Image className={shape} src={avatarUrl} mode="aspectFill" onError={() => setUnavailable(avatarUrl)} />
    ) : (
        <View className={shape}>
            <Text>{Array.from(nickname?.trim() ?? '')[0] || (small ? 'G' : '🎓')}</Text>
        </View>
    );
}
