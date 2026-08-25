import { ChannelProvider, ChannelSendResult, ValidationResult, InAppMessage } from '../types';

export class InAppProvider implements ChannelProvider {
  readonly channel = 'in_app';
  readonly name = 'in-app';
  
  private messages: Map<string, InAppMessage[]> = new Map(); // userId -> messages
  private maxMessagesPerUser = 100;

  async send(message: InAppMessage): Promise<ChannelSendResult> {
    console.log('[InApp] Sending in-app notification:', {
      userId: message.userId,
      title: message.title,
    });
    
    const userMessages = this.messages.get(message.userId) || [];
    userMessages.unshift(message); // Add to front (newest first)
    
    // Trim to max
    if (userMessages.length > this.maxMessagesPerUser) {
      userMessages.length = this.maxMessagesPerUser;
    }
    
    this.messages.set(message.userId, userMessages);
    
    return {
      success: true,
      externalId: `inapp_${Date.now()}_${Math.random().toString(36).substring(7)}`,
      metadata: { provider: 'in_app' },
    };
  }

  async sendBatch(messages: InAppMessage[]): Promise<ChannelSendResult[]> {
    return Promise.all(messages.map(m => this.send(m)));
  }

  async validate(message: InAppMessage): Promise<ValidationResult> {
    const errors: string[] = [];
    
    if (!message.userId) errors.push('Missing user ID');
    if (!message.title && !message.body) errors.push('Missing title and body');
    
    return { valid: errors.length === 0, errors };
  }

  async healthCheck(): Promise<any> {
    const totalMessages = Array.from(this.messages.values()).reduce((sum, msgs) => sum + msgs.length, 0);
    return {
      healthy: true,
      latencyMs: 1,
      details: { 
        provider: 'in_app',
        totalUsers: this.messages.size,
        totalMessages,
      },
    };
  }

  // Query methods
  getMessages(userId: string, limit = 50): InAppMessage[] {
    return this.messages.get(userId)?.slice(0, limit) || [];
  }

  getUnreadCount(userId: string): number {
    return this.messages.get(userId)?.length || 0;
  }

  markAsRead(userId: string, messageId: string): boolean {
    const userMessages = this.messages.get(userId);
    if (!userMessages) return false;
    
    const index = userMessages.findIndex(m => (m as any).id === messageId);
    if (index === -1) return false;
    
    // In real implementation, would have read status
    return true;
  }

  clear(): void {
    this.messages.clear();
  }
}