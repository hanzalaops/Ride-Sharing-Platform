import Handlebars from 'handlebars';
import { readFileSync, existsSync, readdirSync } from 'fs';
import { join, extname } from 'path';
import { 
  TemplateEngine, 
  TemplateRenderRequest, 
  TemplateRenderResult,
  NotificationTemplate,
  TemplateEngine as TemplateEngineType,
} from '../types';

export class TemplateService {
  private templates: Map<string, NotificationTemplate> = new Map();
  private compiledTemplates: Map<string, HandlebarsTemplateDelegate> = new Map();
  private templatesDir: string;
  private autoReload: boolean;

  constructor(templatesDir: string, autoReload: boolean = true) {
    this.templatesDir = templatesDir;
    this.autoReload = autoReload;
    this.registerHelpers();
    this.loadTemplates();
  }

  private registerHelpers(): void {
    // Date formatting helper
    Handlebars.registerHelper('formatDate', (date: Date | string, format: string = 'YYYY-MM-DD') => {
      const d = new Date(date);
      if (format === 'YYYY-MM-DD') {
        return d.toISOString().split('T')[0];
      }
      if (format === 'HH:mm') {
        return d.toTimeString().slice(0, 5);
      }
      if (format === 'full') {
        return d.toLocaleString();
      }
      return d.toISOString();
    });

    // Currency formatting
    Handlebars.registerHelper('formatCurrency', (amount: number, currency: string = 'USD') => {
      return new Intl.NumberFormat('en-US', { style: 'currency', currency }).format(amount / 100);
    });

    // Conditional helper
    Handlebars.registerHelper('ifEquals', (a: any, b: any, options: any) => {
      return a === b ? options.fn(this) : options.inverse(this);
    });

    // Loop helper
    Handlebars.registerHelper('times', (n: number, options: any) => {
      let result = '';
      for (let i = 0; i < n; i++) {
        result += options.fn(i);
      }
      return result;
    });

    // JSON stringify
    Handlebars.registerHelper('json', (context: any) => {
      return JSON.stringify(context, null, 2);
    });
  }

  private loadTemplates(): void {
    if (!existsSync(this.templatesDir)) {
      console.warn(`Templates directory not found: ${this.templatesDir}`);
      this.createDefaultTemplates();
      return;
    }

    const files = readdirSync(this.templatesDir);
    for (const file of files) {
      if (extname(file) === '.hbs' || extname(file) === '.handlebars') {
        const templateName = file.replace(/\.(hbs|handlebars)$/, '');
        const filePath = join(this.templatesDir, file);
        const content = readFileSync(filePath, 'utf-8');
        
        const template: any = {
          id: templateName,
          name: templateName,
          channel: this.inferChannel(templateName),
          content,
          engine: 'handlebars',
          variables: this.extractVariables(content),
          locale: 'en',
          version: 1,
          isActive: true,
          createdAt: new Date(),
          updatedAt: new Date(),
        };

        this.templates.set(templateName, template);
        this.compiledTemplates.set(templateName, Handlebars.compile(content));
      }
    }
  }

  private inferChannel(name: string): 'email' | 'sms' | 'push' | 'in_app' {
    if (name.includes('_email') || name.includes('email_')) return 'email';
    if (name.includes('_sms') || name.includes('sms_')) return 'sms';
    if (name.includes('_push') || name.includes('push_')) return 'push';
    return 'in_app';
  }

  private extractVariables(content: string): string[] {
    const variables = new Set<string>();
    const regex = /\{\{\s*([a-zA-Z0-9_.]+)\s*\}\}/g;
    let match;
    while ((match = regex.exec(content)) !== null) {
      variables.add(match[1]);
    }
    return Array.from(variables);
  }

  private createDefaultTemplates(): void {
    // Create default templates in memory
    const defaults: Record<string, Partial<any>> = {
      ride_requested_email: {
        id: 'ride_requested_email',
        name: 'ride_requested_email',
        channel: 'email',
        subject: 'Your ride has been requested!',
        content: `
<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Ride Requested</title>
</head>
<body style="font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; line-height: 1.6; color: #333; max-width: 600px; margin: 0 auto; padding: 20px;">
  <div style="background: linear-gradient(135deg, #667eea 0%, #764ba2 100%); padding: 30px; border-radius: 12px 12px 0 0; text-align: center;">
    <h1 style="color: white; margin: 0; font-size: 28px;">Ride Requested! 🚗</h1>
  </div>
  <div style="background: #f8f9fa; padding: 30px; border-radius: 0 0 12px 12px;">
    <p style="font-size: 18px; margin-top: 0;">Hi {{customer_name}},</p>
    <p>Your ride has been requested and we're looking for a driver.</p>
    
    <div style="background: white; border-radius: 8px; padding: 20px; margin: 20px 0; border-left: 4px solid #667eea;">
      <h3 style="margin-top: 0; color: #667eea;">Trip Details</h3>
      <p><strong>Pickup:</strong> {{pickup_address}}</p>
      <p><strong>Drop-off:</strong> {{dropoff_address}}</p>
      <p><strong>Estimated Fare:</strong> {{formatCurrency estimated_fare}}</p>
    </div>
    
    <p>We'll notify you when a driver is assigned.</p>
    <p style="color: #666; font-size: 14px;">Track your ride in the app.</p>
  </div>
  <div style="text-align: center; padding: 20px; color: #999; font-size: 12px;">
    <p>RideShare Platform</p>
  </div>
</body>
</html>
        `,
        engine: 'handlebars',
        variables: ['customer_name', 'pickup_address', 'dropoff_address', 'estimated_fare'],
        locale: 'en',
        version: 1,
        isActive: true,
      },
      ride_accepted_email: {
        id: 'ride_accepted_email',
        name: 'ride_accepted_email',
        channel: 'email',
        subject: 'Your ride has been accepted!',
        content: `
<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Driver Assigned</title>
</head>
<body style="font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; line-height: 1.6; color: #333; max-width: 600px; margin: 0 auto; padding: 20px;">
  <div style="background: linear-gradient(135deg, #10b981 0%, #059669 100%); padding: 30px; border-radius: 12px 12px 0 0; text-align: center;">
    <h1 style="color: white; margin: 0; font-size: 28px;">Driver Found! ✅</h1>
  </div>
  <div style="background: #f8f9fa; padding: 30px; border-radius: 0 0 12px 12px;">
    <p style="font-size: 18px; margin-top: 0;">Hi {{customer_name}},</p>
    <p>Your driver has been assigned and is on the way!</p>
    
    <div style="background: white; border-radius: 8px; padding: 20px; margin: 20px 0; border-left: 4px solid #10b981;">
      <h3 style="margin-top: 0; color: #10b981;">Driver Details</h3>
      <p><strong>Name:</strong> {{driver_name}}</p>
      <p><strong>Vehicle:</strong> {{vehicle_type}} {{vehicle_color}} ({{vehicle_plate}})</p>
      <p><strong>Rating:</strong> {{driver_rating}} ⭐</p>
      <p><strong>ETA:</strong> {{eta_minutes}} minutes</p>
    </div>
    
    <p>Track your driver in real-time in the app.</p>
  </div>
  <div style="text-align: center; padding: 20px; color: #999; font-size: 12px;">
    <p>RideShare Platform</p>
  </div>
</body>
</html>
        `,
        engine: 'handlebars',
        variables: ['customer_name', 'driver_name', 'vehicle_type', 'vehicle_color', 'vehicle_plate', 'driver_rating', 'eta_minutes'],
        locale: 'en',
        version: 1,
        isActive: true,
      },
      ride_completed_email: {
        id: 'ride_completed_email',
        name: 'ride_completed_email',
        channel: 'email',
        subject: 'Your ride is complete! 🎉',
        content: `
<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Ride Completed</title>
</head>
<body style="font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; line-height: 1.6; color: #333; max-width: 600px; margin: 0 auto; padding: 20px;">
  <div style="background: linear-gradient(135deg, #f59e0b 0%, #d97706 100%); padding: 30px; border-radius: 12px 12px 0 0; text-align: center;">
    <h1 style="color: white; margin: 0; font-size: 28px;">Ride Complete! 🎉</h1>
  </div>
  <div style="background: #f8f9fa; padding: 30px; border-radius: 0 0 12px 12px;">
    <p style="font-size: 18px; margin-top: 0;">Hi {{customer_name}},</p>
    <p>Your ride has been completed. Thank you for riding with us!</p>
    
    <div style="background: white; border-radius: 8px; padding: 20px; margin: 20px 0; border-left: 4px solid #f59e0b;">
      <h3 style="margin-top: 0; color: #f59e0b;">Trip Summary</h3>
      <p><strong>Distance:</strong> {{distance_km}} km</p>
      <p><strong>Duration:</strong> {{duration_minutes}} minutes</p>
      <p><strong>Fare:</strong> {{formatCurrency total_fare}}</p>
      <p><strong>Payment:</strong> {{payment_method}}</p>
    </div>
    
    <p style="text-align: center; margin: 30px 0;">
      <a href="{{rate_url}}" style="background: linear-gradient(135deg, #667eea 0%, #764ba2 100%); color: white; padding: 14px 28px; border-radius: 8px; text-decoration: none; font-weight: bold; display: inline-block;">Rate Your Driver ⭐</a>
    </p>
  </div>
  <div style="text-align: center; padding: 20px; color: #999; font-size: 12px;">
    <p>RideShare Platform</p>
  </div>
</body>
</html>
        `,
        engine: 'handlebars',
        variables: ['customer_name', 'distance_km', 'duration_minutes', 'total_fare', 'payment_method', 'rate_url'],
        locale: 'en',
        version: 1,
        isActive: true,
      },
      ride_cancelled_email: {
        id: 'ride_cancelled_email',
        name: 'ride_cancelled_email',
        channel: 'email',
        subject: 'Your ride was cancelled',
        content: `
<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Ride Cancelled</title>
</head>
<body style="font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; line-height: 1.6; color: #333; max-width: 600px; margin: 0 auto; padding: 20px;">
  <div style="background: linear-gradient(135deg, #ef4444 0%, #dc2626 100%); padding: 30px; border-radius: 12px 12px 0 0; text-align: center;">
    <h1 style="color: white; margin: 0; font-size: 28px;">Ride Cancelled ❌</h1>
  </div>
  <div style="background: #f8f9fa; padding: 30px; border-radius: 0 0 12px 12px;">
    <p style="font-size: 18px; margin-top: 0;">Hi {{customer_name}},</p>
    <p>Your ride was cancelled. {{cancellation_reason}}</p>
    <p>No charges were made. You can request a new ride anytime.</p>
    <p style="text-align: center; margin: 30px 0;">
      <a href="{{app_url}}" style="background: linear-gradient(135deg, #667eea 0%, #764ba2 100%); color: white; padding: 14px 28px; border-radius: 8px; text-decoration: none; font-weight: bold; display: inline-block;">Request New Ride</a>
    </p>
  </div>
  <div style="text-align: center; padding: 20px; color: #999; font-size: 12px;">
    <p>RideShare Platform</p>
  </div>
</body>
</html>
        `,
        engine: 'handlebars',
        variables: ['customer_name', 'cancellation_reason', 'app_url'],
        locale: 'en',
        version: 1,
        isActive: true,
      },
      ride_requested_sms: {
        id: 'ride_requested_sms',
        name: 'ride_requested_sms',
        channel: 'sms',
        content: 'Your RideShare ride has been requested! Pickup: {{pickup_address}}. We\'ll notify you when a driver is assigned. Track in app: {{app_url}}',
        engine: 'handlebars',
        variables: ['pickup_address', 'app_url'],
        locale: 'en',
        version: 1,
        isActive: true,
      },
      driver_assigned_sms: {
        id: 'driver_assigned_sms',
        name: 'driver_assigned_sms',
        channel: 'sms',
        content: 'Driver {{driver_name}} ({{vehicle_type}} {{vehicle_plate}}) is on the way! ETA: {{eta_minutes}} min. Track live: {{tracking_url}}',
        engine: 'handlebars',
        variables: ['driver_name', 'vehicle_type', 'vehicle_plate', 'eta_minutes', 'tracking_url'],
        locale: 'en',
        version: 1,
        isActive: true,
      },
      ride_completed_push: {
        id: 'ride_completed_push',
        name: 'ride_completed_push',
        channel: 'push',
        subject: 'Ride Complete! 🎉',
        content: 'Your ride is complete. Fare: {{formatCurrency total_fare}}. Rate your driver!',
        engine: 'handlebars',
        variables: ['total_fare'],
        locale: 'en',
        version: 1,
        isActive: true,
      },
    };

    for (const [key, template] of Object.entries(defaults)) {
      const fullTemplate: any = {
        id: key,
        name: key,
        ...template,
        createdAt: new Date(),
        updatedAt: new Date(),
      };
      this.templates.set(key, fullTemplate);
      this.compiledTemplates.set(key, Handlebars.compile(template.content));
    }
  }

  // ============================================
  // Public API
  // ============================================

  async render(request: TemplateRenderRequest): Promise<TemplateRenderResult> {
    const template = this.templates.get(request.templateId);
    if (!template) {
      throw new Error(`Template not found: ${request.templateId}`);
    }

    if (!template.isActive) {
      throw new Error(`Template is inactive: ${request.templateId}`);
    }

    const compiled = this.compiledTemplates.get(request.templateId);
    if (!compiled) {
      throw new Error(`Template not compiled: ${request.templateId}`);
    }

    // Merge data with locale-specific data if needed
    const renderData = {
      ...request.data,
      locale: request.locale || template.locale,
    };

    const html = compiled(renderData);
    
    // Generate text version by stripping HTML
    const text = html
      .replace(/<[^>]*>/g, '')
      .replace(/\s+/g, ' ')
      .trim();

    const subject = template.subject 
      ? Handlebars.compile(template.subject)(renderData)
      : undefined;

    return { subject, html, text };
  }

  getTemplate(templateId: string): NotificationTemplate | undefined {
    return this.templates.get(templateId);
  }

  listTemplates(): NotificationTemplate[] {
    return Array.from(this.templates.values());
  }

  async reload(): Promise<void> {
    this.templates.clear();
    this.compiledTemplates.clear();
    this.loadTemplates();
  }

  // For testing
  getTemplateSource(templateId: string): string | undefined {
    const template = this.templates.get(templateId);
    return template?.content;
  }
}