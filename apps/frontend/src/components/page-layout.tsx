import { Text, View } from '@tarojs/components';
import type { PropsWithChildren } from 'react';

const background = {
    default: 'bg-surface',
    paper: 'bg-paper-gradient bg-surface',
    quiz: 'bg-quiz-gradient bg-accent-soft'
};

export function PageLayout({ title, tone = 'default', children }: PropsWithChildren<{ title?: string; tone?: keyof typeof background }>) {
    return (
        <View className={`min-h-screen text-ink ${background[tone]}`}>
            <View className="mx-auto w-full max-w-lg px-4 pt-4 pb-12">
                {title ? <Text className="mb-4 block text-2xl leading-tight font-extrabold break-words">{title}</Text> : null}
                {children}
            </View>
        </View>
    );
}
