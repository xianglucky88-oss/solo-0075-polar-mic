const ns = 'http://www.w3.org/2000/svg';
function svg(tag, attrs, text) {
    const shape = document.createElementNS(ns, tag);
    for (const [key,value] of Object.entries(attrs)) shape.setAttribute(key, value);
    if (text) shape.textContent = text;
    return shape;
}
function xy(angle, radius) {
    const theta = angle*Math.PI/180;
    return [220+radius*Math.sin(theta),220-radius*Math.cos(theta)];
}
function radiusForRelative(db) {
    return 175*(Math.max(-40,Math.min(0,db))+40)/40;
}
function location(row) { return xy(row.angle, radiusForRelative(row.relative_db)); }
function diamond(angle, radius, size, className) {
    const [cx,cy] = xy(angle, radius);
    const points = `${cx},${cy-size} ${cx+size},${cy} ${cx},${cy+size} ${cx-size},${cy}`;
    return svg('polygon', {points, class: className});
}
export function drawPlot(root, band, maxGap) {
    root.replaceChildren();
    for (const radius of [43.75,87.5,131.25,175]) root.append(svg('circle',{cx:220,cy:220,r:radius,class:'grid'}));
    for (let angle=0;angle<360;angle+=45) {
        const [x,y]=xy(angle,175);
        const [tx,ty]=xy(angle,198);
        root.append(svg('line',{x1:220,y1:220,x2:x,y2:y,class:'grid'}), svg('text',{x:tx,y:ty,'text-anchor':'middle','dominant-baseline':'middle'},`${angle}°`));
    }
    band.points.forEach((row,i) => {
        if (row.relative_db == null) return;
        const [cx,cy]=location(row);
        const next=band.points[(i+1)%band.points.length];
        const gap=(next.angle-row.angle+360)%360;
        if (next.relative_db != null && gap <= maxGap) {
            const [x2,y2]=location(next);
            root.append(svg('line',{x1:cx,y1:cy,x2:x2,y2,class:'curve'}));
        }
        root.append(svg('circle',{cx,cy,r:3.8,class:'value'}));
    });
    // 多瓣分析：按本频最强采样建立的统一半功率线（换算到轴向相对坐标）与各瓣端点。
    const lobes = band.lobes || [];
    if (lobes.length > 0 && band.axis_db != null) {
        const thresholdRelative = lobes[0].threshold_db - band.axis_db;
        root.append(svg('circle', {cx:220, cy:220, r: radiusForRelative(thresholdRelative), class:'threshold-line'}));
        for (const lobe of lobes) {
            for (const endpoint of [lobe.start, lobe.end]) {
                if (endpoint.confirmed && endpoint.angle != null) {
                    root.append(diamond(endpoint.angle, radiusForRelative(thresholdRelative), 5, 'cross-mark'));
                } else if (endpoint.evidence_angle != null) {
                    root.append(diamond(endpoint.evidence_angle, radiusForRelative(thresholdRelative), 5, 'cross-unconfirmed'));
                }
            }
        }
    }
}
