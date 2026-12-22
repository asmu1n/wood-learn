import { Text, View } from '@tarojs/components';
import type { PropsWithChildren, ReactNode } from 'react';

type PageProps = PropsWithChildren<{ header: ReactNode }>;

export function PageLayout({ header, children }: PageProps) {
    return (
        <View className="record-sleeve min-h-screen bg-sleeve-paper font-sans text-base leading-[var(--leading-body)] wrap-anywhere text-sleeve-ink">
            <View className="m-auto max-w-176 px-4 pt-3 pb-12 wide:max-w-[var(--page-max-width)] wide:px-12 wide:py-6">
                <View className="flex min-h-12 items-center justify-between gap-2 rule-y-strong border-rule">
                    <Text className="shrink-0 text-xl font-black tracking-[var(--tracking-display)] narrow:text-base">WOOD LEARN</Text>
                    {typeof header === 'string' ? <Text className="text-right sleeve-caption narrow:tracking-normal">{header}</Text> : header}
                </View>
                {children}
            </View>
        </View>
    );
}
