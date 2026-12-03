export namespace app {
	
	export class BootStatus {
	    url?: string;
	    error?: string;
	    phase?: string;
	    elapsedMs?: number;
	    phaseMs?: number;
	    limitMs?: number;
	    slow?: boolean;
	    detail?: string;
	    done?: number;
	    total?: number;
	    prereq?: prereq.Report;
	
	    static createFrom(source: any = {}) {
	        return new BootStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.error = source["error"];
	        this.phase = source["phase"];
	        this.elapsedMs = source["elapsedMs"];
	        this.phaseMs = source["phaseMs"];
	        this.limitMs = source["limitMs"];
	        this.slow = source["slow"];
	        this.detail = source["detail"];
	        this.done = source["done"];
	        this.total = source["total"];
	        this.prereq = this.convertValues(source["prereq"], prereq.Report);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace prereq {
	
	export class Item {
	    id: string;
	    name: string;
	    required: boolean;
	    status: string;
	    found?: string;
	    path?: string;
	    want?: string;
	    purpose: string;
	    detail?: string;
	    hint?: string;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.required = source["required"];
	        this.status = source["status"];
	        this.found = source["found"];
	        this.path = source["path"];
	        this.want = source["want"];
	        this.purpose = source["purpose"];
	        this.detail = source["detail"];
	        this.hint = source["hint"];
	        this.url = source["url"];
	    }
	}
	export class Report {
	    ok: boolean;
	    items: Item[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.items = this.convertValues(source["items"], Item);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace remote {
	
	export class Access {
	    url: string;
	    qrDataUrl: string;
	    active: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Access(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.qrDataUrl = source["qrDataUrl"];
	        this.active = source["active"];
	    }
	}

}

export namespace update {
	
	export class Info {
	    current: string;
	    latest: string;
	    available: boolean;
	    notes: string;
	
	    static createFrom(source: any = {}) {
	        return new Info(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.latest = source["latest"];
	        this.available = source["available"];
	        this.notes = source["notes"];
	    }
	}

}

